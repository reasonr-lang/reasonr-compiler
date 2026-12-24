package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTextsWorkflow: a language added by export, a translation and import
// (plan 0053, U2); check passes, then fails once a base text changes.
func TestTextsWorkflow(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("contexts/Shop/model.rr", `role user

value CartRow
  items int

aggregate Cart
  id uuid
  items int

  @create
  command(user) Add(n int)
    added(n: n)

  query(user) Find(pageReq PageRequest) page<CartRow>
    return [Cart].page(pageReq).select(CartRow(items: items))

  @title("Added {n, plural, one {# item} other {# items}}")
  notification added(n int)

@title("Carts")
screen Carts
  Table(Cart.Find)
    Columns
      items
`)
	write("apps/Store/app.rr", `@title("Store") @language(en)
app(user) Store
  Menu
    Carts
`)
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := Run(args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := run("check", dir); code != 0 {
		t.Fatalf("check: %d\n%s", code, out)
	}
	if code, out := run("texts", "check", "--lang", "fr", dir); code != 1 || !strings.Contains(out, "missing: ui.signIn") {
		t.Fatalf("texts check before: %d\n%s", code, out)
	}
	export := filepath.Join(t.TempDir(), "fr.json")
	if code, out := run("texts", "export", "--lang", "fr", "-o", export, dir); code != 0 {
		t.Fatalf("export: %d\n%s", code, out)
	}
	var tf TextsFile
	data, _ := os.ReadFile(export)
	if err := json.Unmarshal(data, &tf); err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for i := range tf.Texts {
		u := &tf.Texts[i]
		keys[u.Key] = u.Source
		u.Target = "fr " + u.Source
		if u.Key == "Shop.Cart.added" {
			u.Target = "{n, plural, one {# article ajouté} other {# articles ajoutés}}"
		}
	}
	for _, k := range []string{"Store", "Shop.Carts", "Shop.Cart.added", "ui.signIn"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("the export has no %s: %v", k, keys)
		}
	}
	data, _ = json.Marshal(tf)
	if err := os.WriteFile(export, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run("texts", "import", export, dir); code != 0 {
		t.Fatalf("import: %d\n%s", code, out)
	}
	for _, f := range []string{"contexts/Shop/i18n/texts.fr.rr", "apps/Store/texts.fr.rr", "i18n/texts.fr.rr", "texts.lock"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("import wrote no %s", f)
		}
	}
	if code, out := run("check", "--texts", "fr", dir); code != 0 {
		t.Fatalf("check --texts after the import: %d\n%s", code, out)
	}
	src, _ := os.ReadFile(filepath.Join(dir, "contexts/Shop/model.rr"))
	write("contexts/Shop/model.rr", strings.Replace(string(src), "{# item} other {# items}}", "{# item in the cart} other {# items in the cart}}", 1))
	if code, out := run("texts", "check", "--lang", "fr", dir); code != 1 || !strings.Contains(out, "stale: Shop.Cart.added") {
		t.Fatalf("texts check after a base text changed: %d\n%s", code, out)
	}
	// XLIFF round trip.
	code, out := run("texts", "export", "--lang", "fr", "--all", "--format", "xliff", dir)
	if code != 0 || !strings.Contains(out, `trgLang="fr"`) || !strings.Contains(out, `<unit id="Shop.Cart.added">`) {
		t.Fatalf("xliff: %d\n%s", code, out)
	}
	back, err := readTexts([]byte(out))
	if err != nil || back.Lang != "fr" || len(back.Texts) < 60 {
		t.Fatalf("xliff read back: %v %+v", err, back)
	}
}

// TestTextsLanguageTag: a language with a script (zh-Hant) is exported,
// imported into texts zh-Hant and checked like any other.
func TestTextsLanguageTag(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"contexts/Shop/model.rr": "role user\n\nvalue CartRow\n  items int\n\naggregate Cart\n  id uuid\n  items int\n\n  @create\n  @mcp(hidden)\n  command(user) Add(n int)\n    added(n: n)\n\n  @mcp(hidden)\n  query(user) Find(pageReq PageRequest) page<CartRow>\n    return [Cart].page(pageReq).select(CartRow(items: items))\n\n  @title(\"Added\")\n  notification added(n int)\n\n@title(\"Carts\")\nscreen Carts\n  Table(Cart.Find)\n    Columns\n      items\n",
		"apps/Store/app.rr":      "@title(\"Store\") @language(en)\napp(user) Store\n  Menu\n    Carts\n",
	} {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := Run(args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	export := filepath.Join(t.TempDir(), "zh.json")
	if code, out := run("texts", "export", "--lang", "zh-Hant", "-o", export, dir); code != 0 {
		t.Fatalf("export: %d\n%s", code, out)
	}
	var tf TextsFile
	data, _ := os.ReadFile(export)
	_ = json.Unmarshal(data, &tf)
	for i := range tf.Texts {
		tf.Texts[i].Target = "譯 " + tf.Texts[i].Source
	}
	data, _ = json.Marshal(tf)
	_ = os.WriteFile(export, data, 0o644)
	if code, out := run("texts", "import", export, dir); code != 0 {
		t.Fatalf("import: %d\n%s", code, out)
	}
	if code, out := run("check", dir); code != 0 {
		t.Fatalf("check after the import: %d\n%s", code, out)
	}
	found := false
	_ = filepath.Walk(dir, func(p string, _ os.FileInfo, _ error) error {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), "\ntexts zh-Hant\n") {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("no texts zh-Hant written")
	}
}

// TestTextsSectionTitle: a section's title names its record's field
// ({name}), and so may its translation.
func TestTextsSectionTitle(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"contexts/Shop/model.rr":         "role user\n\nvalue CartCard\n  name string\n\naggregate Cart\n  id uuid\n  name string\n\n  @create\n  @mcp(hidden)\n  command(user) Open(named string)\n    opened(named: named)\n\n  event opened(named string)\n    name = named\n\n  @mcp(hidden)\n  query(user) Card(cartId Cart.Id) CartCard\n    let c = [cartId]\n    if c == none\n      return CartCard(name: \"\")\n    return CartCard(name: c.name)\n\n@title(\"{name}\")\nsection CartPage(cartId Cart.Id) reads Cart.Card\n\n@title(\"Items\")\nscreen CartItems(cartId Cart.Id) in CartPage(order: 10)\n  Card(Cart.Card)\n    name\n",
		"contexts/Shop/i18n/texts.de.rr": "texts de\n  Shop.CartPage \"{name}\"\n",
	} {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(src), 0o644)
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"check", dir}, &out, &errOut); code != 0 || strings.Contains(out.String()+errOut.String(), "E0714") {
		t.Fatalf("a section title's placeholder in its translation:\n%s%s", out.String(), errOut.String())
	}
}
