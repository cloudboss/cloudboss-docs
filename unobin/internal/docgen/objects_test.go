package docgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudboss/unobin/pkg/goschema"
	"github.com/cloudboss/unobin/pkg/lang"
	"github.com/cloudboss/unobin/pkg/typecheck"
)

func TestGenerateDocumentsNestedObjectsAndCollections(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"),
		"module example.com/unobin-library-cdn\n\ngo 1.26\n")
	writeTestFile(t, filepath.Join(dir, "library.go"), `package library

import (
	"github.com/cloudboss/unobin/pkg/defaults"
	"github.com/cloudboss/unobin/pkg/runtime"
)

// Distribution manages a CDN distribution.
type Distribution struct {
	// Origins lists backend origins.
	Origins []Origin `+"`"+`ub:"origins"`+"`"+`
	// Logging configures access logs.
	Logging *Logging `+"`"+`ub:"logging"`+"`"+`
	// ResponseBodies maps body names to definitions.
	ResponseBodies *map[string]ResponseBody `+"`"+`ub:"response-bodies"`+"`"+`
	// EmptyMarker is an empty marker object.
	EmptyMarker *EmptyMarker `+"`"+`ub:"empty-marker"`+"`"+`
}

// Origin defines one content origin.
type Origin struct {
	// DomainName is the origin hostname.
	DomainName string `+"`"+`ub:"domain-name"`+"`"+`
	// Headers adds custom request headers.
	Headers *[]CustomHeader `+"`"+`ub:"headers"`+"`"+`
}

// CustomHeader defines one HTTP header.
type CustomHeader struct {
	// Name is the header name.
	Name string `+"`"+`ub:"name"`+"`"+`
	// Value is the header value.
	Value string `+"`"+`ub:"value"`+"`"+`
}

// Logging configures bucket delivery.
type Logging struct {
	// Bucket is the destination bucket.
	Bucket string `+"`"+`ub:"bucket"`+"`"+`
	// IncludeCookies enables cookie logging.
	IncludeCookies bool `+"`"+`ub:"include-cookies"`+"`"+`
}

// ResponseBody defines a custom error body.
type ResponseBody struct {
	// Content is the response payload.
	Content string `+"`"+`ub:"content"`+"`"+`
}

type EmptyMarker struct{}

type DistributionOutput struct {
	// ID is the distribution identifier.
	ID string `+"`"+`ub:"id"`+"`"+`
	// Endpoints lists assigned edge endpoints.
	Endpoints []EdgeEndpoint `+"`"+`ub:"endpoints"`+"`"+`
}

// EdgeEndpoint describes one assigned endpoint.
type EdgeEndpoint struct {
	// Hostname is the public DNS name.
	Hostname string `+"`"+`ub:"hostname"`+"`"+`
}

func (d Distribution) Defaults() []defaults.Default {
	return []defaults.Default{
		defaults.Value(d.Logging.IncludeCookies, false),
	}
}

func Library() *runtime.Library {
	return &runtime.Library{
		Resources: map[string]runtime.ResourceRegistration{
			"distribution": runtime.MakeResource[
				Distribution, *DistributionOutput, runtime.NoConfig, *Distribution,
			](),
		},
	}
}
`)

	out := filepath.Join(dir, "docs", "reference")
	err := Generate(Options{
		RootDir: dir,
		OutDir:  out,
		Extra:   []goschema.ModuleRoot{{Path: "example.com/none", Dir: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(out, "resources", "distribution.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)

	assertFieldCardContains(t, text, "origins",
		`<code>list(<a class="ub-type-link" href="#input-origins">object</a>)</code>`)
	assertFieldCardContains(t, text, "logging",
		`<code>optional(<a class="ub-type-link" href="#input-logging">object</a>)</code>`)
	assertFieldCardContains(t, text, "response-bodies",
		`<code>optional(map(<a class="ub-type-link" `+
			`href="#input-response-bodies">object</a>))</code>`)
	assertFieldCardContains(t, text, "empty-marker", `<code>optional(object({}))</code>`)
	assertNotContains(t, text, `id="input-empty-marker"`)
	assertNotContains(t, text, "<pre class=\"ub-field-type-block\">")

	assertNotContains(t, text, "Nested objects")
	originsSec := nestedSectionHTML(t, text, "input-origins")
	assertContains(t, originsSec, `<header class="ub-nested-object-header">`)
	assertContains(t, originsSec,
		`id="input-origins"><code>origins</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertContains(t, originsSec, `Origin defines one content origin.`)
	assertFieldCardContains(t, originsSec, "domain-name", "DomainName is the origin hostname.")
	assertFieldCardContains(t, originsSec, "domain-name", "ub-badge--required")
	assertFieldCardContains(t, originsSec, "headers",
		`<code>optional(list(<a class="ub-type-link" `+
			`href="#input-origins-headers">object</a>))</code>`)

	headersSec := nestedSectionHTML(t, text, "input-origins-headers")
	assertContains(t, headersSec,
		`id="input-origins-headers"><code>origins.headers</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertContains(t, headersSec, `CustomHeader defines one HTTP header.`)
	assertFieldCardContains(t, headersSec, "name", "Name is the header name.")
	assertFieldCardContains(t, headersSec, "value", "Value is the header value.")

	loggingSec := nestedSectionHTML(t, text, "input-logging")
	assertContains(t, loggingSec, `id="input-logging"><code>logging</code><a `)
	assertContains(t, loggingSec, `Logging configures bucket delivery.`)
	assertFieldCardContains(t, loggingSec, "bucket", "ub-badge--required")
	assertFieldCardContains(t, loggingSec, "include-cookies",
		`<code class="ub-default-value">false</code>`)
	assertFieldCardNotContains(t, loggingSec, "include-cookies", "ub-badge--required")

	bodiesSec := nestedSectionHTML(t, text, "input-response-bodies")
	assertContains(t, bodiesSec,
		`id="input-response-bodies"><code>response-bodies</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertContains(t, bodiesSec, `ResponseBody defines a custom error body.`)
	assertFieldCardContains(t, bodiesSec, "content", "Content is the response payload.")

	outputEndpoints := nestedSectionHTML(t, text, "output-endpoints")
	assertContains(t, outputEndpoints,
		`id="output-endpoints"><code>endpoints</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertContains(t, outputEndpoints, `EdgeEndpoint describes one assigned endpoint.`)
	assertFieldCardContains(t, outputEndpoints, "hostname", "Hostname is the public DNS name.")
	assertFieldCardNotContains(t, outputEndpoints, "hostname", "ub-badge--required")
	assertBefore(t, text, `id="input-origins"`, "## Input Constraints")
	assertBefore(t, text, "## Outputs", `id="output-endpoints"`)
}

func TestGenerateCollapsesRepeatedStructsIntoSharedSections(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"),
		"module example.com/unobin-library-net\n\ngo 1.26\n")
	writeTestFile(t, filepath.Join(dir, "library.go"), `package library

import (
	"github.com/cloudboss/unobin/pkg/defaults"
	"github.com/cloudboss/unobin/pkg/runtime"
)

type Firewall struct {
	DefaultBehavior Behavior      `+"`"+`ub:"default-behavior"`+"`"+`
	ExtraBehaviors  *[]Behavior   `+"`"+`ub:"extra-behaviors"`+"`"+`
	Ingress         []TrafficRule `+"`"+`ub:"ingress"`+"`"+`
	Egress          []TrafficRule `+"`"+`ub:"egress"`+"`"+`
	PrimaryRetry    RetryPolicy   `+"`"+`ub:"primary-retry"`+"`"+`
	SecondaryRetry  RetryPolicy   `+"`"+`ub:"secondary-retry"`+"`"+`
	SharedCap       *CapConfig    `+"`"+`ub:"cap-config"`+"`"+`
}

type Behavior struct {
	Hooks     []HookSpec `+"`"+`ub:"hooks"`+"`"+`
	CapConfig *CapConfig `+"`"+`ub:"cap-config"`+"`"+`
}

// HookSpec attaches one hook.
type HookSpec struct {
	Target string `+"`"+`ub:"target"`+"`"+`
}

// TrafficRule allows or denies traffic.
type TrafficRule struct {
	Port int64 `+"`"+`ub:"port"`+"`"+`
}

// CapConfig limits request rates.
type CapConfig struct {
	Limit int64 `+"`"+`ub:"limit"`+"`"+`
}

type RetryPolicy struct {
	Attempts int64 `+"`"+`ub:"attempts"`+"`"+`
}

type FirewallOutput struct {
	Ingress []TrafficRule `+"`"+`ub:"ingress"`+"`"+`
	Egress  []TrafficRule `+"`"+`ub:"egress"`+"`"+`
}

func (f Firewall) Defaults() []defaults.Default {
	return []defaults.Default{
		defaults.Value(f.PrimaryRetry.Attempts, int64(3)),
	}
}

func Library() *runtime.Library {
	return &runtime.Library{
		Resources: map[string]runtime.ResourceRegistration{
			"firewall": runtime.MakeResource[
				Firewall, *FirewallOutput, runtime.NoConfig, *Firewall,
			](),
		},
	}
}
`)

	out := filepath.Join(dir, "docs", "reference")
	err := Generate(Options{
		RootDir: dir,
		OutDir:  out,
		Extra:   []goschema.ModuleRoot{{Path: "example.com/none", Dir: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(out, "resources", "firewall.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)

	assertFieldCardContains(t, text, "default-behavior",
		`<code><a class="ub-type-link" href="#input-behavior">object</a></code>`)
	assertFieldCardContains(t, text, "extra-behaviors",
		`<code>optional(list(<a class="ub-type-link" href="#input-behavior">object</a>))</code>`)
	behaviorSec := nestedSectionHTML(t, text, "input-behavior")
	assertContains(t, behaviorSec, `id="input-behavior"><code>behavior</code><a `)
	assertContains(t, behaviorSec, `Used by:`)
	assertContains(t, behaviorSec, `<a href="#inputs"><code>default-behavior</code></a>`)
	assertContains(t, behaviorSec, `<a href="#inputs"><code>extra-behaviors</code></a>`)

	hooksSec := nestedSectionHTML(t, text, "input-behavior-hooks")
	assertContains(t, hooksSec,
		`id="input-behavior-hooks"><code>behavior.hooks</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertNotContains(t, hooksSec, `Used by:`)

	capSec := nestedSectionHTML(t, text, "input-cap-config")
	assertContains(t, capSec, `id="input-cap-config"><code>cap-config</code><a `)
	assertContains(t, capSec, `<a href="#inputs"><code>cap-config</code></a>`)
	assertContains(t, capSec, `<a href="#input-behavior"><code>behavior.cap-config</code></a>`)

	assertFieldCardContains(t, text, "ingress",
		`<code>list(<a class="ub-type-link" href="#input-traffic-rule">object</a>)</code>`)
	assertFieldCardContains(t, text, "egress",
		`<code>list(<a class="ub-type-link" href="#input-traffic-rule">object</a>)</code>`)
	inRule := nestedSectionHTML(t, text, "input-traffic-rule")
	assertContains(t, inRule, `id="input-traffic-rule"><code>traffic-rule</code><a `)
	assertFieldCardContains(t, inRule, "port", "ub-badge--required")

	outRule := nestedSectionHTML(t, text, "output-traffic-rule")
	assertContains(t, outRule, `id="output-traffic-rule"><code>traffic-rule</code><a `)
	assertFieldCardNotContains(t, outRule, "port", "ub-badge--required")

	primaryRetry := nestedSectionHTML(t, text, "input-primary-retry")
	assertFieldCardContains(t, primaryRetry, "attempts",
		`<code class="ub-default-value">3</code>`)
	assertFieldCardNotContains(t, primaryRetry, "attempts", "ub-badge--required")

	secondaryRetry := nestedSectionHTML(t, text, "input-secondary-retry")
	assertFieldCardContains(t, secondaryRetry, "attempts", "ub-badge--required")
	assertFieldCardNotContains(t, secondaryRetry, "attempts", "ub-default-value")
}

func TestGenerateDisambiguatesCollidingSharedFieldNames(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"),
		"module example.com/unobin-library-shared\n\ngo 1.26\n")
	writeTestFile(t, filepath.Join(dir, "library.go"), `package library

import "github.com/cloudboss/unobin/pkg/runtime"

type Widget struct {
	FirstA  AlphaHolderOne `+"`"+`ub:"first-a"`+"`"+`
	SecondA AlphaHolderTwo `+"`"+`ub:"second-a"`+"`"+`
	FirstB  BetaHolderOne  `+"`"+`ub:"first-b"`+"`"+`
	SecondB BetaHolderTwo  `+"`"+`ub:"second-b"`+"`"+`
}

type AlphaHolderOne struct {
	Options AlphaOptions `+"`"+`ub:"options"`+"`"+`
}

type AlphaHolderTwo struct {
	Options AlphaOptions `+"`"+`ub:"options"`+"`"+`
}

type BetaHolderOne struct {
	Options BetaOptions `+"`"+`ub:"options"`+"`"+`
}

type BetaHolderTwo struct {
	Options BetaOptions `+"`"+`ub:"options"`+"`"+`
}

type AlphaOptions struct {
	Alpha string `+"`"+`ub:"alpha"`+"`"+`
}

type BetaOptions struct {
	Beta string `+"`"+`ub:"beta"`+"`"+`
}

type WidgetOutput struct {
	ID string `+"`"+`ub:"id"`+"`"+`
}

func Library() *runtime.Library {
	return &runtime.Library{
		Resources: map[string]runtime.ResourceRegistration{
			"widget": runtime.MakeResource[Widget, *WidgetOutput, runtime.NoConfig, *Widget](),
		},
	}
}
`)

	out := filepath.Join(dir, "docs", "reference")
	err := Generate(Options{
		RootDir: dir,
		OutDir:  out,
		Extra:   []goschema.ModuleRoot{{Path: "example.com/none", Dir: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(out, "resources", "widget.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)

	alphaOpts := nestedSectionHTML(t, text, "input-alpha-options")
	assertContains(t, alphaOpts, `<code>alpha-options</code>`)
	assertContains(t, alphaOpts, `Used by:`)
	assertFieldCardContains(t, alphaOpts, "alpha", `<code>string</code>`)

	betaOpts := nestedSectionHTML(t, text, "input-beta-options")
	assertContains(t, betaOpts, `<code>beta-options</code>`)
	assertContains(t, betaOpts, `Used by:`)
	assertFieldCardContains(t, betaOpts, "beta", `<code>string</code>`)
}

func TestWriteFieldTableCollapsesSyntheticObjectsWithSameDefaults(t *testing.T) {
	shared := typecheck.TObject([]typecheck.ObjectField{
		{Name: "timeout", Type: typecheck.TInteger()},
	})
	fields := map[string]typecheck.Type{
		"primary":   shared,
		"secondary": shared,
	}
	defaults := []lang.DefaultSpec{
		{Field: "input.primary.timeout", Value: "30"},
		{Field: "input.secondary.timeout", Value: "30"},
	}

	var b strings.Builder
	if err := (renderer{}).writeFieldTable(
		&b, "Inputs", "input", fields, nil, true, defaults, nil, nil,
	); err != nil {
		t.Fatal(err)
	}
	got := b.String()

	assertFieldCardContains(t, got, "primary",
		`<code><a class="ub-type-link" href="#input-primary">object</a></code>`)
	assertFieldCardContains(t, got, "secondary",
		`<code><a class="ub-type-link" href="#input-primary">object</a></code>`)
	sec := nestedSectionHTML(t, got, "input-primary")
	assertContains(t, sec, `Used by:`)
	assertFieldCardContains(t, sec, "timeout", `<code class="ub-default-value">30</code>`)
	assertFieldCardNotContains(t, sec, "timeout", "ub-badge--required")
}

func TestGenerateLabelsSharedCollectionFieldAsElement(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"),
		"module example.com/unobin-library-cache\n\ngo 1.26\n")
	writeTestFile(t, filepath.Join(dir, "library.go"), `package library

import "github.com/cloudboss/unobin/pkg/runtime"

type Distribution struct {
	DefaultBehavior DefaultBehavior `+"`"+`ub:"default-behavior"`+"`"+`
	ExtraBehaviors  []ExtraBehavior `+"`"+`ub:"extra-behaviors"`+"`"+`
}

type DefaultBehavior struct {
	Associations []Association `+"`"+`ub:"associations"`+"`"+`
}

type ExtraBehavior struct {
	PathPattern  string        `+"`"+`ub:"path-pattern"`+"`"+`
	Associations []Association `+"`"+`ub:"associations"`+"`"+`
}

type Association struct {
	EventType string `+"`"+`ub:"event-type"`+"`"+`
}

type DistributionOutput struct {
	ID string `+"`"+`ub:"id"`+"`"+`
}

func Library() *runtime.Library {
	return &runtime.Library{
		Resources: map[string]runtime.ResourceRegistration{
			"distribution": runtime.MakeResource[
				Distribution, *DistributionOutput, runtime.NoConfig, *Distribution,
			](),
		},
	}
}
`)

	out := filepath.Join(dir, "docs", "reference")
	err := Generate(Options{
		RootDir: dir,
		OutDir:  out,
		Extra:   []goschema.ModuleRoot{{Path: "example.com/none", Dir: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(out, "resources", "distribution.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)

	assocSec := nestedSectionHTML(t, text, "input-associations")
	assertContains(t, assocSec,
		`id="input-associations"><code>associations</code> `+
			`<span class="ub-nested-object-qualifier">element</span><a `)
	assertContains(t, assocSec,
		`<a href="#input-default-behavior"><code>default-behavior.associations</code></a>`)
	assertContains(t, assocSec,
		`<a href="#input-extra-behaviors"><code>extra-behaviors.associations</code></a>`)
}

func TestGenerateDocumentsNestedConfigurationObjects(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/lib\n\ngo 1.26\n")
	writeTestFile(t, filepath.Join(dir, "library.go"), `package library

import (
	"github.com/cloudboss/unobin/pkg/defaults"
	"github.com/cloudboss/unobin/pkg/runtime"
	"github.com/cloudboss/unobin/pkg/sdk/cfg"
)

type Configuration struct {
	// Endpoints overrides service URLs.
	Endpoints *Endpoints `+"`"+`ub:"endpoints"`+"`"+`
}

// Endpoints overrides one service URL at a time.
type Endpoints struct {
	// S3 overrides the S3 endpoint.
	S3 *string `+"`"+`ub:"s3"`+"`"+`
}

func (c Configuration) Defaults() []defaults.Default {
	return []defaults.Default{
		defaults.NullableValue(c.Endpoints.S3, "https://s3.local"),
	}
}

func Library() *runtime.Library {
	return &runtime.Library{
		Configuration: &cfg.ConfigurationType[*Configuration]{
			New: func() *Configuration {
				return &Configuration{}
			},
		},
	}
}
`)

	out := filepath.Join(dir, "docs", "reference")
	err := Generate(Options{
		RootDir: dir,
		OutDir:  out,
		Extra:   []goschema.ModuleRoot{{Path: "example.com/none", Dir: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(out, "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)

	assertFieldCardContains(t, text, "endpoints",
		`<code>optional(<a class="ub-type-link" href="#config-endpoints">object</a>)</code>`)
	assertFieldCardContains(t, text, "endpoints", "Endpoints overrides service URLs.")

	epSec := nestedSectionHTML(t, text, "config-endpoints")
	assertContains(t, epSec, `Endpoints overrides one service URL at a time.`)
	assertFieldCardContains(t, epSec, "s3", "S3 overrides the S3 endpoint.")
	assertFieldCardContains(t, epSec, "s3",
		`<code class="ub-default-value">https://s3.local</code>`)
}

func TestResolveTypeHTML(t *testing.T) {
	secA := &objectSection{id: "input-a"}
	secB := &objectSection{id: "input-b"}
	fields := []typecheck.ObjectField{{Name: "x", Type: typecheck.TString()}}
	obj := typecheck.TObject(fields)
	openObj := typecheck.TOpenObject(fields)
	emptyObj := typecheck.TObject(nil)

	tests := []struct {
		name     string
		typ      typecheck.Type
		linked   []*objectSection
		wantHTML string
		wantLink bool
	}{
		{
			name:     "primitive",
			typ:      typecheck.TString(),
			wantHTML: "string",
			wantLink: false,
		},
		{
			name:     "empty object stays inline",
			typ:      typecheck.TOptional(emptyObj),
			wantHTML: "optional(object({}))",
			wantLink: false,
		},
		{
			name:     "direct object",
			typ:      obj,
			linked:   []*objectSection{secA},
			wantHTML: `<a class="ub-type-link" href="#input-a">object</a>`,
			wantLink: true,
		},
		{
			name:     "open object",
			typ:      openObj,
			linked:   []*objectSection{secA},
			wantHTML: `open(<a class="ub-type-link" href="#input-a">object</a>)`,
			wantLink: true,
		},
		{
			name:     "optional list of objects",
			typ:      typecheck.TOptional(typecheck.TList(obj)),
			linked:   []*objectSection{secA},
			wantHTML: `optional(list(<a class="ub-type-link" href="#input-a">object</a>))`,
			wantLink: true,
		},
		{
			name:     "map of objects",
			typ:      typecheck.TMap(obj),
			linked:   []*objectSection{secA},
			wantHTML: `map(<a class="ub-type-link" href="#input-a">object</a>)`,
			wantLink: true,
		},
		{
			name:   "tuple with two objects",
			typ:    typecheck.TTuple([]typecheck.Type{obj, obj}),
			linked: []*objectSection{secA, secB},
			wantHTML: `tuple(<a class="ub-type-link" href="#input-a">object</a>, ` +
				`<a class="ub-type-link" href="#input-b">object</a>)`,
			wantLink: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotHTML, gotLink := resolveTypeHTML(tt.typ, tt.linked)
			assertEqual(t, gotHTML, tt.wantHTML)
			if gotLink != tt.wantLink {
				t.Fatalf("expected hasLink=%v, got %v", tt.wantLink, gotLink)
			}
		})
	}
}

func nestedSectionHTML(t *testing.T, text, id string) string {
	t.Helper()
	marker := `id="` + id + `"`
	idx := strings.Index(text, marker)
	if idx == -1 {
		t.Fatalf("expected nested section %q in %q", id, text)
	}
	start := strings.LastIndex(text[:idx], `<section class="ub-nested-object">`)
	if start == -1 {
		t.Fatalf("expected nested section start for %q in %q", id, text)
	}
	depth := 0
	pos := start
	for pos < len(text) {
		nextOpen := strings.Index(text[pos:], "<section")
		nextClose := strings.Index(text[pos:], "</section>")
		if nextClose == -1 {
			break
		}
		if nextOpen != -1 && nextOpen < nextClose {
			depth++
			pos += nextOpen + len("<section")
			continue
		}
		depth--
		pos += nextClose + len("</section>")
		if depth == 0 {
			return text[start:pos]
		}
	}
	t.Fatalf("expected balanced nested section end for %q in %q", id, text)
	return ""
}

func TestOpenObjectTypes(t *testing.T) {
	empty := typecheck.TOpenObject(nil)
	if got := strings.Join(typeLines(empty), "\n"); got != "open(object({}))" {
		t.Fatalf("unexpected empty open type: %s", got)
	}
	nested := typecheck.TList(empty)
	if got := typeSummary(nested); got != "list(open(object))" {
		t.Fatalf("unexpected open summary: %s", got)
	}
	closed := typecheck.TObject(nil)
	if objectDedupKey(empty, typeComment{}, goschema.GoLocation{}, "", nil) ==
		objectDedupKey(closed, typeComment{}, goschema.GoLocation{}, "", nil) {
		t.Fatal("open and closed objects must have separate identities")
	}
}
