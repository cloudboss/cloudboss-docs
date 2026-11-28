package docgen

import (
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strings"
	"unicode"

	"github.com/cloudboss/unobin/pkg/goschema"
)

type commentReader struct {
	rootDir string
	files   map[string]*fileComments
}

type fileComments struct {
	types  map[int]typeComment
	fields map[int]fieldComment
}

type typeComment struct {
	Name   string
	Doc    string
	Fields map[string]string
	Path   string
	Line   int
	Offset int
}

type fieldComment struct {
	Doc   string
	Owner typeComment
}

func newCommentReader(rootDir string) *commentReader {
	return &commentReader{
		rootDir: rootDir,
		files:   map[string]*fileComments{},
	}
}

func (r *commentReader) typeAt(loc goschema.GoLocation) (typeComment, error) {
	if r == nil || loc.Path == "" {
		return typeComment{}, nil
	}
	fc, err := r.loadFile(loc.Path)
	if err != nil {
		return typeComment{}, err
	}
	return fc.types[loc.Offset], nil
}

func (r *commentReader) fieldAt(loc goschema.GoLocation) (fieldComment, error) {
	if r == nil || loc.Path == "" {
		return fieldComment{}, nil
	}
	fc, err := r.loadFile(loc.Path)
	if err != nil {
		return fieldComment{}, err
	}
	return fc.fields[loc.Offset], nil
}

func (r *commentReader) loadFile(path string) (*fileComments, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.rootDir, path)
	}
	if fc, ok := r.files[path]; ok {
		return fc, nil
	}
	parsed, err := parseFileComments(path)
	if err != nil {
		return nil, err
	}
	r.files[path] = parsed
	return parsed, nil
}

func parseFileComments(path string) (*fileComments, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	out := &fileComments{
		types:  map[int]typeComment{},
		fields: map[int]fieldComment{},
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typ, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			pos := fset.PositionFor(typ.Name.Pos(), false)
			tc := typeComment{
				Name:   typ.Name.Name,
				Doc:    renderGoDoc(typeDoc(gen, typ)),
				Fields: fieldComments(typ),
				Path:   path,
				Line:   pos.Line,
				Offset: pos.Offset,
			}
			out.types[pos.Offset] = tc
			if st, ok := typ.Type.(*ast.StructType); ok {
				indexStructFields(fset, st, tc, out.fields)
			}
		}
	}
	return out, nil
}

func indexStructFields(
	fset *token.FileSet,
	st *ast.StructType,
	owner typeComment,
	out map[int]fieldComment,
) {
	if st == nil || st.Fields == nil {
		return
	}
	for _, f := range st.Fields.List {
		doc := ""
		if f.Doc != nil {
			doc = renderGoDoc(f.Doc.Text())
		}
		for _, ident := range f.Names {
			pos := fset.PositionFor(ident.Pos(), false)
			out[pos.Offset] = fieldComment{
				Doc:   doc,
				Owner: owner,
			}
		}
		indexNestedAnonStructs(fset, f.Type, out)
	}
}

func indexNestedAnonStructs(fset *token.FileSet, expr ast.Expr, out map[int]fieldComment) {
	switch t := expr.(type) {
	case *ast.StarExpr:
		indexNestedAnonStructs(fset, t.X, out)
	case *ast.ArrayType:
		indexNestedAnonStructs(fset, t.Elt, out)
	case *ast.MapType:
		indexNestedAnonStructs(fset, t.Value, out)
	case *ast.IndexExpr:
		indexNestedAnonStructs(fset, t.Index, out)
	case *ast.IndexListExpr:
		for _, idx := range t.Indices {
			indexNestedAnonStructs(fset, idx, out)
		}
	case *ast.StructType:
		indexStructFields(fset, t, typeComment{}, out)
	}
}

func typeDoc(gen *ast.GenDecl, typ *ast.TypeSpec) string {
	if typ.Doc != nil {
		return typ.Doc.Text()
	}
	if len(gen.Specs) == 1 && gen.Doc != nil {
		return gen.Doc.Text()
	}
	return ""
}

func fieldComments(typ *ast.TypeSpec) map[string]string {
	st, ok := typ.Type.(*ast.StructType)
	if !ok || st.Fields == nil {
		return nil
	}
	out := map[string]string{}
	for _, f := range st.Fields.List {
		name := fieldName(f)
		if name == "" || f.Doc == nil {
			continue
		}
		out[name] = renderGoDoc(f.Doc.Text())
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func fieldName(f *ast.Field) string {
	if f.Tag != nil {
		tag := strings.Trim(f.Tag.Value, "`")
		name := strings.Split(reflect.StructTag(tag).Get("ub"), ",")[0]
		if name != "" && name != "-" {
			return name
		}
	}
	if len(f.Names) == 0 {
		return ""
	}
	return goNameToKebab(f.Names[0].Name)
}

func renderGoDoc(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	var parser comment.Parser
	var printer comment.Printer
	return strings.TrimSpace(unescapeMarkdownEscapes(string(printer.Markdown(parser.Parse(text)))))
}

func goNameToKebab(s string) string {
	var b strings.Builder
	var prev rune
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(prev) || unicode.IsDigit(prev) || nextIsLower(s, i)) {
				b.WriteByte('-')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
		prev = r
	}
	return b.String()
}

func nextIsLower(s string, byteIndex int) bool {
	for i, r := range s {
		if i <= byteIndex {
			continue
		}
		return unicode.IsLower(r)
	}
	return false
}
