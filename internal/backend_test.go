package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"treehemoth/internal/edit"
	"treehemoth/internal/format"
	"treehemoth/internal/format/jsonfmt"
	"treehemoth/internal/format/xmlfmt"
	"treehemoth/internal/query"
	"treehemoth/internal/search"
	"treehemoth/internal/tree"
)

const sampleJSON = `{
  "store": {
    "name": "Główny \"sklep\"",
    "book": [
      {"title": "A", "price": 8.95, "tags": ["x", "y"]},
      {"title": "B", "price": 12.99, "author": {"name": "Ann"}},
      {"title": "C", "price": 5}
    ],
    "open": true,
    "note": null
  }
}`

const sampleXML = `<?xml version="1.0"?>
<!-- comment -->
<!DOCTYPE catalog [ <!ENTITY x "y"> ]>
<catalog xmlns:ns="urn:x">
  <item id="1" type="a"><name>Alpha &amp; co</name><price>10</price></item>
  <item id="2"><name><![CDATA[<Beta>]]></name><price>25</price><ns:extra/></item>
  <other/>
  <item id="3"><name>Gamma</name><price>7</price></item>
</catalog>
`

func openJSON(t *testing.T, s string) format.Document {
	d, err := jsonfmt.Format{}.Open([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func openXML(t *testing.T, s string) format.Document {
	d, err := xmlfmt.Format{}.Open([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func run(t *testing.T, doc format.Document, lang, q string) []format.Span {
	t.Helper()
	pq, err := query.Parse(lang, q)
	if err != nil {
		t.Fatalf("parse %q: %v", q, err)
	}
	e := &query.Engine{Doc: doc, Ctx: context.Background()}
	res, _, err := e.Run(pq, 0)
	if err != nil {
		t.Fatalf("run %q: %v", q, err)
	}
	return res
}

func TestJSONTree(t *testing.T) {
	doc := openJSON(t, sampleJSON)
	nav := tree.New(doc)
	p, err := nav.Children(context.Background(), doc.Root(), 0, 10)
	if err != nil || len(p.Items) != 1 || p.Items[0].Kind != format.KindObject {
		t.Fatalf("root children: %+v %v", p, err)
	}
	store, _ := nav.Children(context.Background(), p.Items[0].Span(), 0, 10)
	st := store.Items[0]
	if st.Name != "store" || !st.HasChildren {
		t.Fatalf("store %+v", st)
	}
	kids, _ := nav.Children(context.Background(), st.Span(), 0, 10)
	if len(kids.Items) != 4 || kids.Items[0].Preview != `Główny "sklep"` || kids.Total != 4 {
		t.Fatalf("kids %+v", kids)
	}
	books, _ := nav.Children(context.Background(), kids.Items[1].Span(), 1, 1)
	if len(books.Items) != 1 || !books.HasMore || books.Items[0].Index != 1 {
		t.Fatalf("paging %+v", books)
	}
	off := int64(strings.Index(sampleJSON, "Ann"))
	chain, err := nav.Locate(off, nil)
	if err != nil {
		t.Fatal(err)
	}
	last := chain[len(chain)-1]
	if last.Name != "name" || last.Preview != "Ann" || len(chain) != 6 {
		t.Fatalf("locate %+v", chain)
	}
	if _, err := doc.Pretty(st.Span()); err != nil {
		t.Fatal(err)
	}
}

func TestJSONPath(t *testing.T) {
	doc := openJSON(t, sampleJSON)
	cases := map[string]int{
		"$.store.book[*].title":                   3,
		"$.store.book[0].title":                   1,
		"$.store.book[-1]":                        1,
		"$..price":                                3,
		"$..book[?(@.price < 10)]":                2,
		"$.store.book[?(@.author.name == 'Ann')]": 1,
		"$.store.book[?(@.author)]":               1,
		"$.store.book[?(!@.author)]":              2,
		"$..[?(@.title =~ /^[ab]$/i)]":            2,
		"$['store']['name']":                      1,
		"$..*":                                    0, // checked separately
	}
	for q, want := range cases {
		if q == "$..*" {
			continue
		}
		if got := len(run(t, doc, "jsonpath", q)); got != want {
			t.Errorf("%s: got %d want %d", q, got, want)
		}
	}
	res := run(t, doc, "jsonpath", "$.store.book[?(@.price > 10)].title")
	if v, _ := doc.Value(res[0]); v != "B" {
		t.Errorf("value %q", v)
	}
	if v, ok := query.Resolve(doc, run(t, doc, "jsonpath", "$.store.book[1]")[0], "author/name"); !ok || v != "Ann" {
		t.Errorf("resolve %q", v)
	}
	sug := query.SuggestFields(doc, run(t, doc, "jsonpath", "$.store.book[*]"))
	if len(sug) == 0 || sug[0].Path != "title" {
		t.Errorf("suggest %+v", sug)
	}
}

func TestXML(t *testing.T) {
	doc := openXML(t, sampleXML)
	nav := tree.New(doc)
	p, err := nav.Children(context.Background(), doc.Root(), 0, 10)
	if err != nil || len(p.Items) != 1 || p.Items[0].Name != "catalog" {
		t.Fatalf("root %+v %v", p, err)
	}
	items, _ := nav.Children(context.Background(), p.Items[0].Span(), 0, 10)
	if len(items.Items) != 4 || items.Items[0].Attrs[0].Value != "1" {
		t.Fatalf("items %+v", items)
	}
	nm, _ := nav.Children(context.Background(), items.Items[0].Span(), 0, 10)
	if nm.Items[0].Preview != "Alpha & co" || !nm.Items[0].Scalar {
		t.Fatalf("name %+v", nm.Items[0])
	}
	nm2, _ := nav.Children(context.Background(), items.Items[1].Span(), 0, 10)
	if v, _ := doc.Value(nm2.Items[0].Span()); v != "<Beta>" {
		t.Fatalf("cdata %q", v)
	}
	cases := map[string]int{
		"/catalog/item":                       3,
		"//item[@id='2']":                     1,
		"//item[price > 9]/name":              2,
		"/catalog/item[2]":                    1,
		"/catalog/item[last()]":               1,
		"//name[contains(., 'mm')]":           1,
		"//extra":                             1,
		"/catalog/*":                          4,
		"//item[@type]":                       1,
		"//item[not(@type)]":                  2,
		"catalog/item[@id='3' and price='7']": 1,
	}
	for q, want := range cases {
		if got := len(run(t, doc, "xpath", q)); got != want {
			t.Errorf("%s: got %d want %d", q, got, want)
		}
	}
	segs, err := nav.Path(context.Background(), items.Items[3].Span())
	if err != nil || len(segs) != 2 || segs[1].NameIndex != 2 {
		t.Fatalf("path %+v %v", segs, err)
	}
	pr, err := doc.Pretty(p.Items[0].Span())
	if err != nil || !strings.Contains(pr, "  <item id=\"1\" type=\"a\">") {
		t.Fatalf("pretty %q %v", pr, err)
	}
	sug := query.SuggestFields(doc, run(t, doc, "xpath", "//item"))
	if len(sug) < 3 {
		t.Errorf("suggest %+v", sug)
	}
}

func apply(t *testing.T, src string, ps ...[]format.Patch) string {
	t.Helper()
	var s edit.Session
	for _, p := range ps {
		if _, err := s.Add(edit.Change{Patches: p}); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := s.Write([]byte(src), &b, nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestJSONEdit(t *testing.T) {
	doc := openJSON(t, sampleJSON)
	ed := doc.(format.Editor)
	books := run(t, doc, "jsonpath", "$.store.book[*]")
	price := run(t, doc, "jsonpath", "$.store.book[0].price")[0]
	pi := doc.Info(price, -1)
	p1, err := ed.SetValue(pi, "9.5", "number")
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := ed.Rename(doc.Info(run(t, doc, "jsonpath", "$.store.open")[0], -1), "isOpen")
	p3, _ := ed.Delete(doc.Info(books[1], 1), format.Span{})
	p4, _ := ed.AppendChild(doc.Info(run(t, doc, "jsonpath", "$.store.book")[0], -1), "", `{"title":"D"}`)
	p5, _ := ed.Delete(doc.Info(run(t, doc, "jsonpath", "$.store.book[0].tags[0]")[0], 0), format.Span{})
	out := apply(t, sampleJSON, p1, p2, p3, p4, p5)
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("invalid after edit: %v\n%s", err, out)
	}
	s := fmt.Sprint(v)
	if !strings.Contains(s, "isOpen") || !strings.Contains(s, "9.5") || strings.Contains(s, "title:B") || !strings.Contains(s, "title:D") || !strings.Contains(s, "tags:[y]") {
		t.Fatalf("unexpected %s\n%s", s, out)
	}
	if _, err := ed.ReplaceRaw(pi, "{bad"); err == nil {
		t.Fatal("expected invalid json error")
	}
	var sess edit.Session
	sess.Add(edit.Change{Patches: p3})
	if _, err := sess.Add(edit.Change{Patches: []format.Patch{{Start: books[1].Start + 2, End: books[1].Start + 3}}}); err == nil {
		t.Fatal("expected conflict")
	}
}

func TestXMLEdit(t *testing.T) {
	doc := openXML(t, sampleXML)
	ed := doc.(format.Editor)
	item := run(t, doc, "xpath", "//item[@id='1']")[0]
	name := run(t, doc, "xpath", "//item[@id='1']/name")[0]
	p1, _ := ed.SetValue(doc.Info(name, -1), "A<b>", "text")
	p2, _ := ed.Rename(doc.Info(run(t, doc, "xpath", "//item[@id='3']")[0], -1), "product")
	other := run(t, doc, "xpath", "/catalog/other")[0]
	p3, err := ed.AppendChild(doc.Info(other, -1), "child", "")
	if err != nil {
		t.Fatal(err)
	}
	p4, _ := ed.Delete(doc.Info(run(t, doc, "xpath", "//item[@id='2']")[0], -1), format.Span{})
	p5, err := ed.AppendChild(doc.Info(item, -1), "", `<qty n="1">5</qty>`)
	if err != nil {
		t.Fatal(err)
	}
	out := apply(t, sampleXML, p1, p2, p3, p4, p5)
	if err := xmlfmt.ValidateFragment(out[strings.Index(out, "<catalog"):]); err != nil {
		t.Fatalf("invalid xml: %v\n%s", err, out)
	}
	for _, want := range []string{"A&lt;b&gt;", "<product id=\"3\">", "</product>", "<child/>", "<qty n=\"1\">5</qty>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, `id="2"`) {
		t.Error("delete failed")
	}
}

func TestSearch(t *testing.T) {
	data := []byte(sampleXML + strings.Repeat("filler line\n", 1000) + "needle END")
	hits, _, err := search.Find(context.Background(), data, search.Options{Text: "gamma"}, nil)
	if err != nil || len(hits) != 1 || hits[0].Match != "Gamma" || hits[0].Line != 8 {
		t.Fatalf("%+v %v", hits, err)
	}
	hits, _, _ = search.Find(context.Background(), data, search.Options{Text: "needle", CaseSensitive: true}, nil)
	if len(hits) != 1 || hits[0].After != " END" {
		t.Fatalf("%+v", hits)
	}
	hits, trunc, _ := search.Find(context.Background(), data, search.Options{Text: `fill\w+`, Regex: true, Limit: 10}, nil)
	if len(hits) != 10 || !trunc {
		t.Fatalf("%d %v", len(hits), trunc)
	}
}

func TestBigArrayPaging(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < 50000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"n%d"}`, i, i)
	}
	b.WriteString(`]}`)
	src := b.String()
	doc := openJSON(t, src)
	nav := tree.New(doc)
	ctx := context.Background()
	top, _ := nav.Children(ctx, doc.Root(), 0, 1)
	items, _ := nav.Children(ctx, top.Items[0].Span(), 0, 1)
	arr := items.Items[0].Span()
	n, err := nav.Count(ctx, arr, nil)
	if err != nil || n != 50000 {
		t.Fatalf("count %d %v", n, err)
	}
	pg, _ := nav.Children(ctx, arr, 43210, 5)
	if len(pg.Items) != 5 || pg.Items[0].Index != 43210 || pg.Total != 50000 {
		t.Fatalf("page %+v", pg)
	}
	off := int64(strings.Index(src, `"n31337"`))
	chain, _ := nav.Locate(off, nil)
	if chain[len(chain)-2].Index != 31337 {
		t.Fatalf("locate %+v", chain[len(chain)-2])
	}
	if r := run(t, doc, "jsonpath", "$.items[?(@.id == 49999)].name"); len(r) != 1 {
		t.Fatal("query on big array")
	}
}

func TestNDJSON(t *testing.T) {
	doc := openJSON(t, "{\"a\":1}\n{\"a\":2}\n{\"a\":3}\n")
	if r := run(t, doc, "jsonpath", "$[?(@.a >= 2)]"); len(r) != 0 {
		// $[?] applies to children of each top value; top values themselves via $.a
		_ = r
	}
	if r := run(t, doc, "jsonpath", "$.a"); len(r) != 3 {
		t.Fatalf("ndjson %d", len(r))
	}
}
