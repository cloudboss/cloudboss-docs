package docgen

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"

	"github.com/cloudboss/unobin/pkg/goschema"
	"github.com/cloudboss/unobin/pkg/lang"
	"github.com/cloudboss/unobin/pkg/typecheck"
)

type topFieldSpec struct {
	Name string
	Type typecheck.Type
}

type collectedObject struct {
	typ          typecheck.Type
	inCollection bool
}

type objectRef struct {
	parent       *objectSection
	fieldName    string
	inCollection bool
}

type objectSection struct {
	open          bool
	id            string
	title         string
	fromFieldName bool
	ownerName     string
	description   string
	canonicalPath string
	fields        []typecheck.ObjectField
	refs          []objectRef
}

type fieldLinkKey struct {
	parent    *objectSection
	fieldName string
}

type objectPlan struct {
	scope     string
	topAnchor string
	sections  []*objectSection
	links     map[fieldLinkKey][]*objectSection
}

func buildObjectPlan(
	scope string,
	topAnchor string,
	topFields []topFieldSpec,
	defaults []lang.DefaultSpec,
	locations map[string]goschema.GoLocation,
	comments *commentReader,
) (*objectPlan, error) {
	plan := &objectPlan{
		scope:     scope,
		topAnchor: topAnchor,
		links:     map[fieldLinkKey][]*objectSection{},
	}
	byKey := map[string]*objectSection{}
	var queue []*objectSection

	registerField := func(
		parent *objectSection,
		parentPath string,
		fieldName string,
		typ typecheck.Type,
	) error {
		objects := collectNonEmptyObjects(typ)
		if len(objects) == 0 {
			return nil
		}
		fieldPath := fieldName
		if parentPath != "" {
			fieldPath = parentPath + "." + fieldName
		}
		linked := make([]*objectSection, 0, len(objects))
		for _, item := range objects {
			ref := objectRef{
				parent:       parent,
				fieldName:    fieldName,
				inCollection: item.inCollection,
			}
			owner, firstLoc, err := resolveObjectOwner(fieldPath, item.typ, locations, comments)
			if err != nil {
				return err
			}
			key := objectDedupKey(item.typ, owner, firstLoc, fieldPath, defaults)
			if existing, ok := byKey[key]; ok {
				addObjectRef(&existing.refs, ref)
				linked = append(linked, existing)
				continue
			}
			sec := &objectSection{
				open:          item.typ.Open,
				ownerName:     owner.Name,
				description:   owner.Doc,
				canonicalPath: fieldPath,
				fields:        item.typ.Fields,
				refs:          []objectRef{ref},
			}
			byKey[key] = sec
			plan.sections = append(plan.sections, sec)
			queue = append(queue, sec)
			linked = append(linked, sec)
		}
		plan.links[fieldLinkKey{parent: parent, fieldName: fieldName}] = linked
		return nil
	}

	for _, field := range topFields {
		if err := registerField(nil, "", field.Name, field.Type); err != nil {
			return nil, err
		}
	}
	for len(queue) > 0 {
		sec := queue[0]
		queue = queue[1:]
		for _, field := range sec.fields {
			err := registerField(
				sec,
				sec.canonicalPath,
				field.Name,
				displayObjectFieldType(field),
			)
			if err != nil {
				return nil, err
			}
		}
	}

	assignObjectSectionIdentities(plan)
	return plan, nil
}

func addObjectRef(refs *[]objectRef, ref objectRef) {
	for i := range *refs {
		if (*refs)[i].parent == ref.parent && (*refs)[i].fieldName == ref.fieldName {
			(*refs)[i].inCollection = (*refs)[i].inCollection && ref.inCollection
			return
		}
	}
	*refs = append(*refs, ref)
}

func collectNonEmptyObjects(typ typecheck.Type) []collectedObject {
	var out []collectedObject
	var walk func(typecheck.Type, bool)
	walk = func(t typecheck.Type, inCollection bool) {
		switch t.Kind {
		case typecheck.Optional:
			if t.Elem != nil {
				walk(*t.Elem, inCollection)
			}
		case typecheck.List, typecheck.Map:
			if t.Elem != nil {
				walk(*t.Elem, true)
			}
		case typecheck.Tuple:
			for _, elem := range t.Elems {
				walk(elem, true)
			}
		case typecheck.Union:
			for _, elem := range t.Elems {
				walk(elem, inCollection)
			}
		case typecheck.Object:
			if len(t.Fields) > 0 {
				out = append(out, collectedObject{typ: t, inCollection: inCollection})
			}
		}
	}
	walk(typ, false)
	return out
}

func resolveObjectOwner(
	path string,
	obj typecheck.Type,
	locations map[string]goschema.GoLocation,
	comments *commentReader,
) (typeComment, goschema.GoLocation, error) {
	if len(locations) == 0 {
		return typeComment{}, goschema.GoLocation{}, nil
	}
	for _, field := range obj.Fields {
		loc, ok := locations[path+"."+field.Name]
		if !ok || loc.Path == "" {
			continue
		}
		fc, err := comments.fieldAt(loc)
		if err != nil {
			return typeComment{}, goschema.GoLocation{}, err
		}
		return fc.Owner, loc, nil
	}
	return typeComment{}, goschema.GoLocation{}, nil
}

func objectDedupKey(
	obj typecheck.Type,
	owner typeComment,
	firstLoc goschema.GoLocation,
	path string,
	defaults []lang.DefaultSpec,
) string {
	relDefaults := subtreeDefaultsKey(path, defaults)
	if obj.Open {
		relDefaults += "|open"
	}
	if owner.Path != "" {
		return fmt.Sprintf("type:%s:%d|%s", owner.Path, owner.Offset, relDefaults)
	}
	if firstLoc.Path != "" {
		return fmt.Sprintf("anon:%s:%d|%s", firstLoc.Path, firstLoc.Offset, relDefaults)
	}
	return fmt.Sprintf("struct:%s|%s", objectTypeSignature(obj), relDefaults)
}

func subtreeDefaultsKey(path string, defaults []lang.DefaultSpec) string {
	if path == "" || len(defaults) == 0 {
		return ""
	}
	prefix := path + "."
	var entries []string
	for _, def := range defaults {
		field := strings.TrimPrefix(def.Field, "input.")
		if !strings.HasPrefix(field, prefix) || strings.Contains(field, "[") {
			continue
		}
		rel := strings.TrimPrefix(field, prefix)
		entries = append(entries, fmt.Sprintf("%s:%t:%s", rel, def.Optional, def.Value))
	}
	sort.Strings(entries)
	return strings.Join(entries, "|")
}

func objectTypeSignature(typ typecheck.Type) string {
	switch typ.Kind {
	case typecheck.Optional:
		return wrapperSignature("optional", typ.Elem)
	case typecheck.List:
		return wrapperSignature("list", typ.Elem)
	case typecheck.Map:
		return wrapperSignature("map", typ.Elem)
	case typecheck.Tuple:
		return listSignature("tuple", typ.Elems)
	case typecheck.Union:
		return listSignature("union", typ.Elems)
	case typecheck.Object:
		var b strings.Builder
		b.WriteString("object(")
		b.WriteString(strconv.FormatBool(typ.Open))
		b.WriteString(":{")
		for _, field := range typ.Fields {
			fmt.Fprintf(&b, "%s:%t:%t:%s;",
				field.Name, field.Optional, field.Defaulted, objectTypeSignature(field.Type))
		}
		b.WriteString("})")
		return b.String()
	default:
		return typ.String()
	}
}

func wrapperSignature(name string, elem *typecheck.Type) string {
	if elem == nil {
		return name + "(unknown)"
	}
	return name + "(" + objectTypeSignature(*elem) + ")"
}

func listSignature(name string, elems []typecheck.Type) string {
	parts := make([]string, len(elems))
	for i, elem := range elems {
		parts[i] = objectTypeSignature(elem)
	}
	return name + "(" + strings.Join(parts, ",") + ")"
}

func assignObjectSectionIdentities(plan *objectPlan) {
	titleCounts := map[string]int{}
	sharedLeafCandidate := map[*objectSection]bool{}

	for _, sec := range plan.sections {
		if len(sec.refs) == 1 && sec.refs[0].parent == nil {
			titleCounts[sec.refs[0].fieldName]++
			continue
		}
		if len(sec.refs) <= 1 {
			continue
		}
		if sameRefFieldName(sec.refs) {
			sec.title = sec.refs[0].fieldName
			sec.fromFieldName = true
			sharedLeafCandidate[sec] = true
			titleCounts[sec.title]++
			continue
		}
		if sec.ownerName != "" {
			sec.title = goNameToKebab(sec.ownerName)
		} else {
			sec.title = sec.refs[0].fieldName
			sec.fromFieldName = true
		}
		titleCounts[sec.title]++
	}

	for _, sec := range plan.sections {
		if sharedLeafCandidate[sec] && titleCounts[sec.title] > 1 && sec.ownerName != "" {
			sec.title = goNameToKebab(sec.ownerName)
			sec.fromFieldName = false
		}
	}

	usedIDs := map[string]bool{}
	for _, sec := range plan.sections {
		if len(sec.refs) == 1 {
			ref := sec.refs[0]
			sec.fromFieldName = true
			if ref.parent == nil {
				sec.title = ref.fieldName
			} else {
				sec.title = ref.parent.title + "." + ref.fieldName
			}
		}
		sec.id = uniqueAnchorID(plan.scope, sec.title, usedIDs)
	}
}

func (s *objectSection) headingSuffix() string {
	if !s.fromFieldName || len(s.refs) == 0 {
		return ""
	}
	for _, ref := range s.refs {
		if !ref.inCollection {
			return ""
		}
	}
	return ` <span class="ub-nested-object-qualifier">element</span>`
}

func sameRefFieldName(refs []objectRef) bool {
	if len(refs) == 0 {
		return false
	}
	name := refs[0].fieldName
	for _, ref := range refs[1:] {
		if ref.fieldName != name {
			return false
		}
	}
	return true
}

func uniqueAnchorID(scope string, title string, used map[string]bool) string {
	raw := strings.ReplaceAll(title, ".", "-")
	if scope != "" {
		raw = scope + "-" + raw
	}
	base := slugText(raw)
	if !used[base] {
		used[base] = true
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

func resolveTypeHTML(typ typecheck.Type, linked []*objectSection) (string, bool) {
	index := 0
	hasLink := false
	var format func(typecheck.Type) string
	format = func(t typecheck.Type) string {
		switch t.Kind {
		case typecheck.Optional:
			return formatWrappedTypeHTML("optional", t.Elem, format)
		case typecheck.List:
			return formatWrappedTypeHTML("list", t.Elem, format)
		case typecheck.Map:
			return formatWrappedTypeHTML("map", t.Elem, format)
		case typecheck.Tuple:
			parts := make([]string, len(t.Elems))
			for i, elem := range t.Elems {
				parts[i] = format(elem)
			}
			return "tuple(" + strings.Join(parts, ", ") + ")"
		case typecheck.Union:
			parts := make([]string, len(t.Elems))
			for i, elem := range t.Elems {
				parts[i] = format(elem)
			}
			return strings.Join(parts, " | ")
		case typecheck.Object:
			if len(t.Fields) == 0 {
				if t.Open {
					return "open(object({}))"
				}
				return "object({})"
			}
			label := "object"
			if index < len(linked) {
				sec := linked[index]
				index++
				hasLink = true
				label = fmt.Sprintf(`<a class="ub-type-link" href="#%s">object</a>`,
					html.EscapeString(sec.id))
			}
			if t.Open {
				return "open(" + label + ")"
			}
			return label
		default:
			return html.EscapeString(t.String())
		}
	}
	return format(typ), hasLink
}

func formatWrappedTypeHTML(
	name string,
	elem *typecheck.Type,
	format func(typecheck.Type) string,
) string {
	if elem == nil {
		return name + "(unknown)"
	}
	return name + "(" + format(*elem) + ")"
}

func writeNestedObjectSections(
	b *strings.Builder,
	plan *objectPlan,
	includeRequired bool,
	defaults []lang.DefaultSpec,
	locations map[string]goschema.GoLocation,
	comments *commentReader,
) error {
	if plan == nil || len(plan.sections) == 0 {
		return nil
	}
	defaultMap := defaultsByField(defaults)
	valueDefaults := valueDefaultsByField(defaults)
	b.WriteString("\n<div class=\"ub-nested-objects\">\n")
	for _, sec := range plan.sections {
		b.WriteString("<section class=\"ub-nested-object\">\n")
		b.WriteString("<header class=\"ub-nested-object-header\">\n")
		escapedID := html.EscapeString(sec.id)
		fmt.Fprintf(
			b,
			"<h3 class=\"ub-nested-object-title\" id=\"%s\"><code>%s</code>%s"+
				"<a class=\"headerlink\" href=\"#%s\" title=\"Permanent link\">&para;</a></h3>\n",
			escapedID,
			html.EscapeString(sec.title),
			sec.headingSuffix(),
			escapedID,
		)
		if len(sec.refs) > 1 {
			writeUsedBy(b, plan.topAnchor, sec.refs)
		}
		writeDescriptionParagraphs(b, "ub-nested-object-description", sec.description)
		if sec.open {
			writeOpenObjectNote(b, "This object")
		}
		b.WriteString("</header>\n")
		b.WriteString("<div class=\"ub-fields\">\n")
		for _, field := range sec.fields {
			fieldPath := sec.canonicalPath + "." + field.Name
			desc, err := nestedFieldDescription(locations[fieldPath], comments)
			if err != nil {
				return err
			}
			_, hasDefault := defaultMap[fieldPath]
			valueDefault, hasValueDefault := valueDefaults[fieldPath]
			typ := displayObjectFieldType(field)
			typeHTML, hasLinks := resolveTypeHTML(
				typ,
				plan.links[fieldLinkKey{parent: sec, fieldName: field.Name}],
			)
			if !hasLinks {
				typeHTML = ""
			}
			required := false
			if includeRequired {
				required = objectFieldRequired(field, hasDefault)
			}
			writeFieldCard(b, fieldCard{
				Name:            field.Name,
				Type:            typ,
				TypeHTML:        typeHTML,
				IncludeRequired: includeRequired,
				Required:        required,
				HasDefault:      includeRequired && hasValueDefault,
				Default:         valueDefault.Value,
				Description:     desc,
			})
		}
		b.WriteString("</div>\n")
		b.WriteString("</section>\n")
	}
	b.WriteString("</div>\n")
	return nil
}

func writeUsedBy(b *strings.Builder, topAnchor string, refs []objectRef) {
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		href := "#" + topAnchor
		label := ref.fieldName
		if ref.parent != nil {
			href = "#" + ref.parent.id
			label = ref.parent.title + "." + ref.fieldName
		}
		parts = append(parts, fmt.Sprintf(`<a href="%s"><code>%s</code></a>`,
			html.EscapeString(href), html.EscapeString(label)))
	}
	fmt.Fprintf(b, "<p class=\"ub-nested-object-used-by\">Used by: %s</p>\n",
		strings.Join(parts, ", "))
}

func nestedFieldDescription(loc goschema.GoLocation, comments *commentReader) (string, error) {
	if loc.Path == "" {
		return "", nil
	}
	fc, err := comments.fieldAt(loc)
	if err != nil {
		return "", err
	}
	return fc.Doc, nil
}
