package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// testRepo: testdata/projekt als frisches git-Repo, Arbeitsverzeichnis dort.
func testRepo(t *testing.T) *repo {
	t.Helper()
	ziel := t.TempDir()
	if err := os.CopyFS(ziel, os.DirFS("testdata/projekt")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", ziel}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Chdir(ziel)
	cache = map[string]*datei{}
	r, err := ladeRepo()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.graph(); err != nil {
		t.Fatal(err)
	}
	return r
}

func symbolNamen(t *testing.T, f string) []string {
	t.Helper()
	d, err := lies(f)
	if err != nil || d == nil {
		t.Fatalf("%s: %v", f, err)
	}
	var out []string
	for _, s := range d.symbole {
		out = append(out, s.art+" "+s.voll()+sigTeil(s.sig))
	}
	return out
}

func TestSymbole(t *testing.T) {
	testRepo(t)
	for f, want := range map[string][]string{
		"pkg/a/a.go":      {"struct Arena", "function Parse(raw []byte) (*Arena, error)", "method Arena.Run(n int)"},
		"client/main.gd":  {"function _ready()", "function _open()", "const Hud"},
		"tools/helfer.py": {"const GRENZE", "function h(x)", "class Werk", "method Werk.h(self)"},
	} {
		got := symbolNamen(t, f)
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: %q fehlt in %q", f, w, got)
			}
		}
	}
}

func TestImporte(t *testing.T) {
	r := testRepo(t)
	for f, want := range map[string][]string{
		"pkg/b/b.go":     {"pkg/a/a.go"},
		"client/main.gd": {"client/hud.gd"},
		"client/kind.gd": {"client/main.gd"},
		"tools/p.py":     {"tools/helfer.py"},
	} {
		if got := r.importiert[f]; !slices.Equal(got, want) {
			t.Errorf("%s importiert %q, erwartet %q", f, got, want)
		}
	}
}

// zeilen: "klasse pfad:zeile[?]" je Treffer, ausgeblendete als "fremd(grund) pfad:zeile".
func zeilen(e *ergebnis) []string {
	var out []string
	for _, t := range e.rest {
		h := ""
		if t.hinweis {
			h = "?"
		}
		out = append(out, t.klasse+" "+t.pfad+":"+itoa(t.zeile)+h)
	}
	for g, ts := range e.fremd {
		for _, t := range ts {
			out = append(out, "fremd("+g+") "+t.pfad+":"+itoa(t.zeile))
		}
	}
	return out
}

func TestLeser(t *testing.T) {
	r := testRepo(t)
	faelle := []struct {
		ziel       string
		defs       int
		hat, nicht []string
	}{
		{"a.Parse", 1,
			[]string{"Aufruf pkg/b/b.go:15", "Prosa pkg/b/b.go:18", "Kommentar pkg/a/a.go:8"},
			[]string{"Aufruf pkg/b/b.go:14"}},
		{"Parse", 1,
			[]string{"fremd(anderes Paket/Datei: flag.Parse) pkg/b/b.go:14"}, nil},
		{"Arena", 1,
			[]string{"Referenz pkg/b/b.go:10", "Referenz pkg/a/a.go:9",
				"fremd(gleichnamige Deklaration (Feld, Parameter, lokal)) pkg/b/b.go:10",
				"fremd(Feld/Methode eines Werts) pkg/b/b.go:17"}, nil},
		{"Arena.Run", 1, []string{"Aufruf pkg/b/b.go:16?", "Aufruf pkg/a/a.go:14?"}, nil},
		{"_open", 1,
			[]string{"Aufruf client/main.gd:7", "Aufruf client/kind.gd:4", "Text client/main.gd:6",
				"Andere Datei client/main.tscn:1", "Kommentar client/main.gd:11"}, nil},
		{"hud.gd:text", 1,
			[]string{"Aufruf client/main.gd:5", "fremd(Feld/Methode eines Werts) client/main.gd:8",
				"Prosa client/main.gd:9"},
			[]string{"Text client/main.gd:9"}},
		{"helfer.h", 1, []string{"Aufruf tools/p.py:3?", "Aufruf tools/helfer.py:9", "Kommentar tools/helfer.py:4"}, nil},
		{"Werk.h", 1, nil, nil},
	}
	for _, f := range faelle {
		e, err := r.suchen(parseZiel(f.ziel))
		if err != nil {
			t.Fatal(err)
		}
		if len(e.defs) != f.defs {
			t.Errorf("%s: %d Definitionen, erwartet %d: %v", f.ziel, len(e.defs), f.defs, e.defs)
		}
		got := zeilen(e)
		for _, w := range f.hat {
			if !slices.Contains(got, w) {
				t.Errorf("%s: %q fehlt in\n  %s", f.ziel, w, strings.Join(got, "\n  "))
			}
		}
		for _, w := range f.nicht {
			if slices.Contains(got, w) {
				t.Errorf("%s: %q sollte fehlen", f.ziel, w)
			}
		}
	}
}

// TestIndex: Format, Argumentreihenfolge, "-", Ueberspringen, Doppelte, Budget.
func TestIndex(t *testing.T) {
	r := testRepo(t)
	a := "pkg/a/a.go: Arena 4-6, Parse 9-11, Arena.Run 13-15\n"
	h := "tools/helfer.py: h 3-5, Werk 7-9, Werk.h 8-9\n"
	faelle := []struct {
		name  string
		pfade []string
		want  string
	}{
		{"reihenfolge", []string{"tools/p.py", "tools/helfer.py", "pkg/a/a.go"}, "tools/p.py: -\n" + h + a},
		{"doppelte und uebersprungene",
			[]string{"pkg/a/a.go", "pkg/a/a.go", "pkg", "fehlt.go", "client/main.tscn", "client/main.gd"},
			a + "client/main.gd: _ready 4-9, _open 12-13\n"},
		{"nichts verwertbar", []string{"pkg", "fehlt.go", "client/main.tscn"}, ""},
	}
	for _, f := range faelle {
		if got := index(r, f.pfade, stdIndex); got != f.want {
			t.Errorf("%s:\n got %q\nwant %q", f.name, got, f.want)
		}
	}
	// Budget: erste Zeile ganz, zweite bis zum letzten ganzen Eintrag gekuerzt.
	gekuerzt := "tools/helfer.py: h 3-5 …(+2)\n"
	budget := len(a + gekuerzt)
	if got := index(r, []string{"pkg/a/a.go", "tools/helfer.py"}, budget); got != a+gekuerzt {
		t.Errorf("budget kuerzen:\n got %q\nwant %q", got, a+gekuerzt)
	}
	// Weitere Dateien danach: nur die letzte Zeile nennt sie (zaehlt nicht mit).
	rest := []string{"pkg/a/a.go", "tools/helfer.py", "tools/p.py", "client/kind.gd"}
	want := a + gekuerzt + "… nicht gezeigt: tools/p.py, client/kind.gd\n"
	if got := index(r, rest, budget); got != want {
		t.Errorf("budget rest:\n got %q\nwant %q", got, want)
	}
	// Passt auch kein Eintrag mehr, entfaellt die Zeile ganz.
	knapp := len(a) + 10
	want = a + "… nicht gezeigt: tools/helfer.py\n"
	if got := index(r, []string{"pkg/a/a.go", "tools/helfer.py"}, knapp); got != want {
		t.Errorf("budget knapp:\n got %q\nwant %q", got, want)
	}
}

// TestIndexUnversioniert: unversionierte Datei erscheint (git ls-files --others).
func TestIndexUnversioniert(t *testing.T) {
	testRepo(t)
	if err := os.MkdirAll("pkg/c", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("pkg/c/c.go", []byte("package c\n\ntype Neu struct {\n\tX int\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache = map[string]*datei{}
	r, err := ladeRepo()
	if err != nil {
		t.Fatal(err)
	}
	want := "pkg/c/c.go: Neu 3-5\n"
	if got := index(r, []string{"pkg/c/c.go"}, stdIndex); got != want {
		t.Errorf("unversionierte Datei:\n got %q\nwant %q", got, want)
	}
	// Auch verwendung findet die Definition dort (git grep --untracked).
	if err := r.graph(); err != nil {
		t.Fatal(err)
	}
	text, gefunden, err := verwendung(r, parseZiel("Neu"), stdVerwendung)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Definition Neu: pkg/c/c.go:3-5 struct Neu\n"; !gefunden || text != want {
		t.Errorf("unversionierte Datei in verwendung: gefunden=%v, %q", gefunden, text)
	}
}

// TestVerwendung: Definition, Gruppierung mit Bereich, Dateiebene, "?",
// Verhalten ohne Definition (Exit 2 ohne Ausgabe).
func TestVerwendung(t *testing.T) {
	r := testRepo(t)
	faelle := []struct {
		ziel string
		want string
	}{
		{"Arena.Run",
			"Definition Run: pkg/a/a.go:13-15 method Arena.Run(n int)\n" +
				"Aufrufe: pkg/a/a.go Arena.Run 13-15 (14?), pkg/b/b.go Use 13-19 (16?)\n"},
		{"helfer.h",
			"Definition h: tools/helfer.py:3-5 function h(x)\n" +
				"Aufrufe: tools/helfer.py Werk.h 8-9 (9), tools/p.py Dateiebene (3?)\n" +
				"Sonst: Kommentar 1\n"},
		{"neu.hilfe",
			"Definition hilfe: neu/paar.py:1-2 function hilfe(z)\n" +
				"Aufrufe: neu/paar.py doppelt 5-7 (6, 7)\n"},
		{"_open", // Text, andere Datei, Kommentar, Dateiebene-los
			"Definition _open: client/main.gd:12-13 function _open()\n" +
				"Aufrufe: client/kind.gd f 3-4 (4), client/main.gd _ready 4-9 (7)\n" +
				"Text (dynamisch): client/main.gd:6\n" +
				"Sonst: Kommentar 1, Andere Datei 1\n"},
		{"Arena", // Referenzen, mehrere Fundstellen je Gruppe, ausgeblendete
			"Definition Arena: pkg/a/a.go:4-6 struct Arena\n" +
				"Referenzen: pkg/a/a.go Parse 9-11 (9, 10), pkg/a/a.go Arena.Run 13-15 (13), pkg/b/b.go Opt 9-11 (10)\n" +
				"Sonst: Kommentar 2, ausgeblendet 2\n"},
		{"h", // zwei Definitionen
			"Definition h: tools/helfer.py:3-5 function h(x)\n" +
				"Definition h: tools/helfer.py:8-9 method Werk.h(self)\n" +
				"Achtung: 2 Definitionen passen\n" +
				"Aufrufe: tools/helfer.py Werk.h 8-9 (9), tools/p.py Dateiebene (3?)\n" +
				"Sonst: Kommentar 1\n"},
	}
	for _, f := range faelle {
		got, gefunden, err := verwendung(r, parseZiel(f.ziel), stdVerwendung)
		if err != nil {
			t.Fatalf("%s: %v", f.ziel, err)
		}
		if !gefunden {
			t.Errorf("%s: keine Definition gefunden", f.ziel)
		}
		if got != f.want {
			t.Errorf("%s:\n got %q\nwant %q", f.ziel, got, f.want)
		}
	}
	// Knappes Budget: Definition bleibt stehen, Gruppen entfallen.
	got, _, err := verwendung(r, parseZiel("neu.hilfe"), 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "Definition hilfe:") || strings.Contains(got, "Aufrufe") {
		t.Errorf("knappes Budget: %q", got)
	}
	// Ohne Definition im Repo: keine Ausgabe, gefunden false.
	got, gefunden, err := verwendung(r, parseZiel("gibtesnicht"), stdVerwendung)
	if err != nil {
		t.Fatal(err)
	}
	if gefunden || got != "" {
		t.Errorf("ohne Definition: gefunden=%v, Ausgabe %q", gefunden, got)
	}
}

func TestJavaSymbole(t *testing.T) {
	testRepo(t)
	faelle := map[string][]string{
		"java/p1/Konto.java": {
			"class Konto", "field Konto.KONSTANTE", "field Konto.saldo",
			"constructor Konto.Konto(int saldo)", "method Konto.neu(int saldo)",
			"method Konto.einzahlen(int betrag)",
		},
		"java/p1/Aussen.java": {
			"class Aussen", "class Aussen.Innen", "method Aussen.Innen.innen()",
			"method Aussen.helfen()",
		},
		"java/p1/Farbe.java": {
			"enum Farbe", "enum_constant Farbe.ROT", "enum_constant Farbe.BLAU",
			"field Farbe.code", "constructor Farbe.Farbe(int code)", "method Farbe.wert()",
		},
		"java/p1/Hilfe.java": {
			"interface Hilfe", "method Hilfe.hilf()", "method Hilfe.standard()",
		},
		"java/p1/Punkt.java": {
			"record Punkt(int x, int y)", "method Punkt.summe()",
		},
		"java/p2/Nutzer.java": {
			"class Nutzer implements Hilfe", "field Nutzer.konto", "field Nutzer.paar",
			"method Nutzer.lauf()",
		},
		"java/p2/Paar.java": {
			"class Paar", "method Paar.mach()",
		},
	}
	for f, want := range faelle {
		got := symbolNamen(t, f)
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", f, got, want)
		}
	}
	d, err := lies("java/p1/Konto.java")
	if err != nil || d == nil {
		t.Fatal(err)
	}
	for _, s := range d.symbole {
		if s.art == "field" && s.voll() == "Konto.KONSTANTE" && (s.von != 4 || s.bis != 4) {
			t.Errorf("Feld %s: Bereich %d-%d, erwartet 4-4", s.voll(), s.von, s.bis)
		}
	}
}

func TestJavaImporte(t *testing.T) {
	r := testRepo(t)
	want := []string{
		"java/p1/Aussen.java", "java/p1/Farbe.java", "java/p1/Hilfe.java",
		"java/p1/Konto.java", "java/p1/Punkt.java",
	}
	if got := r.importiert["java/p2/Nutzer.java"]; !slices.Equal(got, want) {
		t.Errorf("Nutzer.java importiert %q, erwartet %q", got, want)
	}
	for _, f := range []string{"java/p1/Konto.java", "java/p1/Aussen.java", "java/p2/Paar.java"} {
		if got := r.importiert[f]; len(got) != 0 {
			t.Errorf("%s importiert %q, erwartet keine Kanten", f, got)
		}
	}
	if got := r.importiertVon["java/p1/Konto.java"]; !slices.Contains(got, "java/p2/Nutzer.java") {
		t.Errorf("importiertVon Konto: %q", got)
	}
}

func TestJavaLeser(t *testing.T) {
	r := testRepo(t)
	faelle := []struct {
		ziel       string
		defs       int
		defText    string
		hat, nicht []string
	}{
		{"Konto.einzahlen", 1, "method Konto.einzahlen(int betrag)",
			[]string{"Aufruf java/p2/Nutzer.java:19?", "Aufruf java/p2/Nutzer.java:34",
				"Aufruf java/p2/Nutzer.java:35?", "Text java/p2/Nutzer.java:36",
				"Text java/p2/Nutzer.java:38", "Prosa java/p2/Nutzer.java:40"},
			[]string{"Text java/p2/Nutzer.java:40", "Aufruf java/p2/Nutzer.java:19"}},
		{"Konto.java:einzahlen", 1, "method Konto.einzahlen(int betrag)",
			[]string{"Aufruf java/p2/Nutzer.java:34", "Text java/p2/Nutzer.java:38"}, nil},
		{"Konto.neu", 1, "method Konto.neu(int saldo)",
			[]string{"Referenz java/p2/Nutzer.java:9", "Aufruf java/p2/Nutzer.java:20",
				"Aufruf java/p2/Nutzer.java:22", "Aufruf java/p2/Nutzer.java:23"},
			[]string{"Aufruf java/p2/Nutzer.java:20?"}},
		{"neu", 1, "method Konto.neu(int saldo)",
			[]string{"Aufruf java/p2/Nutzer.java:20"}, nil},
		{"p1.Konto.neu", 1, "method Konto.neu(int saldo)",
			[]string{"Aufruf java/p2/Nutzer.java:23"}, nil},
		{"Hilfe.hilf", 1, "method Hilfe.hilf()",
			[]string{"Aufruf java/p1/Hilfe.java:8", "Aufruf java/p2/Nutzer.java:21"},
			[]string{"Aufruf java/p2/Nutzer.java:21?"}},
		{"standard", 1, "method Hilfe.standard()",
			[]string{"Aufruf java/p2/Nutzer.java:26"}, []string{"Aufruf java/p2/Nutzer.java:26?"}},
		{"Konto", 1, "class Konto",
			[]string{"Referenz java/p2/Nutzer.java:18", "Referenz java/p2/Nutzer.java:34",
				"Referenz java/p2/Nutzer.java:42"}, nil},
		{"p1.Konto", 1, "class Konto",
			[]string{"Referenz java/p2/Nutzer.java:14"}, nil},
		{"Konto.KONSTANTE", 1, "field Konto.KONSTANTE",
			[]string{"Referenz java/p2/Nutzer.java:42"}, nil},
		{"Konto.Konto", 1, "constructor Konto.Konto(int saldo)", nil, nil},
		{"Farbe", 1, "enum Farbe", []string{"Referenz java/p2/Nutzer.java:24"}, nil},
		{"Farbe.ROT", 1, "enum_constant Farbe.ROT",
			[]string{"Referenz java/p2/Nutzer.java:24"}, nil},
		{"Aussen.Innen", 1, "class Aussen.Innen",
			[]string{"Referenz java/p2/Nutzer.java:31"}, nil},
		{"Aussen.Innen.innen", 1, "method Aussen.Innen.innen()",
			[]string{"Aufruf java/p2/Nutzer.java:32?"}, nil},
		{"Punkt", 1, "record Punkt(int x, int y)",
			[]string{"Referenz java/p2/Nutzer.java:29"}, nil},
		{"Paar.mach", 1, "method Paar.mach()",
			[]string{"Aufruf java/p2/Nutzer.java:28?"}, nil},
		{"saldo", 1, "field Konto.saldo",
			[]string{"Referenz java/p1/Konto.java:8", "Referenz java/p2/Nutzer.java:41?"}, nil},
	}
	for _, f := range faelle {
		e, err := r.suchen(parseZiel(f.ziel))
		if err != nil {
			t.Fatal(err)
		}
		if len(e.defs) != f.defs {
			t.Errorf("%s: %d Definitionen, erwartet %d: %v", f.ziel, len(e.defs), f.defs, e.defs)
		} else if f.defText != "" && e.defs[0].text != f.defText {
			t.Errorf("%s: Definition %q, erwartet %q", f.ziel, e.defs[0].text, f.defText)
		}
		got := zeilen(e)
		for _, w := range f.hat {
			if !slices.Contains(got, w) {
				t.Errorf("%s: %q fehlt in\n  %s", f.ziel, w, strings.Join(got, "\n  "))
			}
		}
		for _, w := range f.nicht {
			if slices.Contains(got, w) {
				t.Errorf("%s: %q sollte fehlen", f.ziel, w)
			}
		}
	}
}

func TestJavaMehrdeutig(t *testing.T) {
	r := testRepo(t)
	for f, inhalt := range map[string]string{
		"java/p3/Doppelt.java": "package p3;\npublic class Doppelt {\n    public static void m() {}\n}\n",
		"java/p4/Doppelt.java": "package p4;\npublic class Doppelt {\n    public static void m() {}\n}\n",
		"java/p2/Kreuz.java": "package p2;\nimport p3.*;\nimport p4.*;\npublic class Kreuz {\n" +
			"    void x() {\n        Doppelt.m();\n    }\n}\n",
	} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(inhalt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cache = map[string]*datei{}
	r, err := ladeRepo()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.graph(); err != nil {
		t.Fatal(err)
	}
	d, _ := lies("java/p2/Kreuz.java")
	if a := r.javaTypAufloesen(d, "Doppelt"); !a.mehrdeutig || a.ok {
		t.Errorf("Doppelt: %+v, erwartet mehrdeutig", a)
	}
	e, err := r.suchen(parseZiel("Doppelt.m"))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.defs) != 2 {
		t.Errorf("Doppelt.m: %d Definitionen, erwartet 2", len(e.defs))
	}
	got := zeilen(e)
	if !slices.Contains(got, "Aufruf java/p2/Kreuz.java:6?") || slices.Contains(got, "Aufruf java/p2/Kreuz.java:6") {
		t.Errorf("Doppelt.m in Kreuz: %q", got)
	}
}

func TestJavaIndex(t *testing.T) {
	r := testRepo(t)
	want := "java/p1/Aussen.java: Aussen 3-12, Aussen.Innen 4-8, Aussen.Innen.innen 5-7, Aussen.helfen 10-11\n" +
		"java/p1/Farbe.java: Farbe 3-16, Farbe.Farbe 9-11, Farbe.wert 13-15\n" +
		"java/p1/Hilfe.java: Hilfe 3-10, Hilfe.hilf 4-5, Hilfe.standard 7-9\n" +
		"java/p1/Konto.java: Konto 3-18, Konto.Konto 7-9, Konto.neu 11-13, Konto.einzahlen 15-17\n" +
		"java/p1/Punkt.java: Punkt 3-7, Punkt.summe 4-6\n" +
		"java/p2/Nutzer.java: Nutzer 13-44, Nutzer.lauf 17-43\n" +
		"java/p2/Paar.java: Paar 3-6, Paar.mach 4-5\n"
	got := index(r, []string{
		"java/p1/Aussen.java", "java/p1/Farbe.java", "java/p1/Hilfe.java",
		"java/p1/Konto.java", "java/p1/Punkt.java", "java/p2/Nutzer.java", "java/p2/Paar.java",
	}, stdIndex)
	if got != want {
		t.Errorf("Java-Index:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "ROT") || strings.Contains(got, "KONSTANTE") {
		t.Errorf("Felder/Konstanten im Index: %q", got)
	}
}

func TestJavaVerwendung(t *testing.T) {
	r := testRepo(t)
	faelle := []struct {
		ziel string
		want string
	}{
		{"Konto.einzahlen",
			"Definition einzahlen: java/p1/Konto.java:15-17 method Konto.einzahlen(int betrag)\n" +
				"Aufrufe: java/p2/Nutzer.java Nutzer.lauf 17-43 (19?, 34, 35?)\n" +
				"Text (dynamisch): java/p2/Nutzer.java:36, java/p2/Nutzer.java:38\n" +
				"Sonst: Prosa 1\n"},
		{"Aussen.Innen",
			"Definition Innen: java/p1/Aussen.java:4-8 class Aussen.Innen\n" +
				"Referenzen: java/p2/Nutzer.java Nutzer.lauf 17-43 (31, 31)\n"},
		{"Farbe.ROT",
			"Definition ROT: java/p1/Farbe.java:4-4 enum_constant Farbe.ROT\n" +
				"Referenzen: java/p2/Nutzer.java Nutzer.lauf 17-43 (24)\n"},
		{"Konto",
			"Definition Konto: java/p1/Konto.java:3-18 class Konto\n" +
				"Referenzen: java/p1/Konto.java Konto.neu 11-13 (11, 12), " +
				"java/p2/Nutzer.java Dateiebene (6, 9), " +
				"java/p2/Nutzer.java Nutzer 13-44 (14, 14), " +
				"java/p2/Nutzer.java Nutzer.lauf 17-43 (18, 18, 22, 23, 34, 34, 42)\n" +
				"Sonst: ausgeblendet 1\n"},
		{"Aussen.Innen.innen",
			"Definition innen: java/p1/Aussen.java:5-7 method Aussen.Innen.innen()\n" +
				"Aufrufe: java/p2/Nutzer.java Nutzer.lauf 17-43 (32?)\n" +
				"Sonst: ausgeblendet 2\n"},
	}
	for _, f := range faelle {
		got, gefunden, err := verwendung(r, parseZiel(f.ziel), stdVerwendung)
		if err != nil {
			t.Fatalf("%s: %v", f.ziel, err)
		}
		if !gefunden {
			t.Errorf("%s: keine Definition gefunden", f.ziel)
		}
		if got != f.want {
			t.Errorf("%s:\n got %q\nwant %q", f.ziel, got, f.want)
		}
	}
	got, _, err := verwendung(r, parseZiel("Konto.einzahlen"), 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "Definition einzahlen:") || strings.Contains(got, "Aufrufe") {
		t.Errorf("knappes Budget: %q", got)
	}
	got, gefunden, err := verwendung(r, parseZiel("gibtesnicht"), stdVerwendung)
	if err != nil {
		t.Fatal(err)
	}
	if gefunden || got != "" {
		t.Errorf("ohne Definition: gefunden=%v, Ausgabe %q", gefunden, got)
	}
}

func TestJavaTempo(t *testing.T) {
	testRepo(t)
	for i := 0; i < 300; i++ {
		dir := fmt.Sprintf("java/viele/p%d", i%20)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		inhalt := fmt.Sprintf(`package p%d;

import p1.Konto;

public class C%d {
    private Konto k = new Konto(%d);

    public void lauf%d(int x) {
        k.einzahlen(x);
        Konto.neu(x);
        int y = x + %d;
        String s = "einzahlen";
    }
}
`, i%20, i, i, i, i)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("C%d.java", i)), []byte(inhalt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cache = map[string]*datei{}
	start := time.Now()
	r, err := ladeRepo()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.graph(); err != nil {
		t.Fatal(err)
	}
	e, err := r.suchen(parseZiel("Konto.einzahlen"))
	if err != nil {
		t.Fatal(err)
	}
	if dauer := time.Since(start); dauer > time.Second {
		t.Errorf("300 Java-Dateien: %v (> 1 s), Treffer %d", dauer, len(e.rest))
	}
}

func TestQueriesKompilieren(t *testing.T) {
	for ext, sp := range sprachen {
		if err := sp.laden(); err != nil {
			t.Errorf("%s: %v", ext, err)
		}
	}
	if _, err := os.Stat(filepath.Join("grammatik", "gdscript", "HERKUNFT.md")); err != nil {
		t.Error("grammatik/gdscript/HERKUNFT.md fehlt")
	}
}
