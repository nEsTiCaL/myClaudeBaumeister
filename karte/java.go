package main

import (
	"sort"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// Java-Helfer: Symbol-Nachbereitung, Paket-/Typindex, Import- und Typaufloesung.

func javaIstTypArt(art string) bool {
	switch art {
	case "class", "interface", "enum", "record", "annotation":
		return true
	}
	return false
}

// javaImportAngabe parst "import [static] a.b.C[.*];".
func javaImportAngabe(roh string) (importAngabe, bool) {
	s := strings.TrimSpace(roh)
	s = strings.TrimSpace(strings.TrimSuffix(s, ";"))
	if !strings.HasPrefix(s, "import") {
		return importAngabe{}, false
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "import"))
	var imp importAngabe
	if strings.HasPrefix(s, "static") && len(s) > 6 && (s[6] == ' ' || s[6] == '\t' || s[6] == '\n') {
		imp.statisch = true
		s = strings.TrimSpace(s[6:])
	}
	if strings.HasSuffix(s, ".*") {
		imp.stern = true
		s = strings.TrimSuffix(s, ".*")
	}
	s = strings.Join(strings.Fields(s), "")
	if s == "" {
		return importAngabe{}, false
	}
	imp.ziel = s
	return imp, true
}

// javaSymboleNachbereiten setzt volle Elternteile aus den Byte-Bereichen der
// Typdefinitionen und macht Felder/Enum-Konstanten zu Einzelzeilen-Symbolen.
func javaSymboleNachbereiten(out []symbol) []symbol {
	typen := make([]int, 0, len(out))
	for i := range out {
		if javaIstTypArt(out[i].art) {
			typen = append(typen, i)
		}
		if out[i].art == "field" || out[i].art == "enum_constant" {
			out[i].von, out[i].bis = out[i].nameZeile, out[i].nameZeile
		}
	}
	// aeussere Typen zuerst: frueherer Start, bei gleichem Start groesserer Bereich
	order := append([]int(nil), typen...)
	sort.Slice(order, func(a, b int) bool {
		x, y := out[order[a]], out[order[b]]
		if x.startByte != y.startByte {
			return x.startByte < y.startByte
		}
		return x.endByte > y.endByte
	})
	enthaelt := func(t, s symbol) bool {
		return t.startByte <= s.startByte && t.endByte >= s.endByte &&
			(t.startByte < s.startByte || t.endByte > s.endByte)
	}
	for _, i := range order {
		s := &out[i]
		best := -1
		for _, j := range order {
			if j == i || !enthaelt(out[j], *s) {
				continue
			}
			if best < 0 || out[j].endByte-out[j].startByte < out[best].endByte-out[best].startByte {
				best = j
			}
		}
		if best >= 0 {
			s.parent = out[best].voll()
		} else {
			s.parent = ""
		}
	}
	for i := range out {
		if javaIstTypArt(out[i].art) {
			continue
		}
		best := -1
		for _, j := range typen {
			if !enthaelt(out[j], out[i]) {
				continue
			}
			if best < 0 || out[j].endByte-out[j].startByte < out[best].endByte-out[best].startByte {
				best = j
			}
		}
		if best >= 0 {
			out[i].parent = out[best].voll()
		}
	}
	return out
}

// javaIndexAufbau: Paket -> Dateien und paket.Toptyp -> Dateien.
func (r *repo) javaIndexAufbau() {
	r.javaPakete = map[string][]string{}
	r.javaTypen = map[string][]string{}
	for _, f := range r.quellen(nil) {
		if !strings.HasSuffix(f, ".java") {
			continue
		}
		d, err := lies(f)
		if err != nil || d == nil {
			continue
		}
		r.javaRegistrieren(d)
	}
}

func (r *repo) javaRegistrieren(d *datei) {
	if d.paket != "" {
		r.javaPakete[d.paket] = haengeEindeutig(r.javaPakete[d.paket], d.pfad)
	}
	for _, s := range d.symbole {
		if s.parent != "" || !javaIstTypArt(s.art) {
			continue
		}
		key := s.name
		if d.paket != "" {
			key = d.paket + "." + s.name
		}
		r.javaTypen[key] = haengeEindeutig(r.javaTypen[key], d.pfad)
	}
}

func haengeEindeutig(liste []string, s string) []string {
	for _, x := range liste {
		if x == s {
			return liste
		}
	}
	return append(liste, s)
}

// javaTypDateien: vollqualifizierter Typname -> Dateien und Typname relativ
// zur Datei (z.B. "Aussen.Innen"). Es gewinnt das laengste Praefix, das ein
// Toptyp im Index ist.
func (r *repo) javaTypDateien(qual string) ([]string, string, bool) {
	teile := strings.Split(qual, ".")
	for i := len(teile); i >= 1; i-- {
		key := strings.Join(teile[:i], ".")
		if files := r.javaTypen[key]; len(files) > 0 {
			typ := strings.Join(teile[i-1:], ".")
			var out []string
			for _, f := range files {
				if typ == teile[i-1] || r.javaHatTyp(f, typ) {
					out = append(out, f)
				}
			}
			if len(out) > 0 {
				sort.Strings(out)
				return out, typ, true
			}
		}
	}
	return nil, "", false
}

// javaAufl: Ergebnis der Typnamensauflösung in einer Datei.
type javaAufl struct {
	dateien    []string
	typ        string // voller Typname relativ zur Datei, z.B. "Aussen.Innen"
	ok         bool
	mehrdeutig bool
}

// javaTypAufloesen loest einen Typnamen (einfach, verschachtelt oder voll
// qualifiziert) im Kontext von d auf: eigener Datei, expliziter Import,
// gleiches Paket, Wildcard-Import.
func (r *repo) javaTypAufloesen(d *datei, name string) javaAufl {
	name = strings.TrimSpace(name)
	if name == "" {
		return javaAufl{}
	}
	if strings.Contains(name, ".") {
		if dateien, typ, ok := r.javaTypDateien(name); ok {
			if len(dateien) == 1 {
				return javaAufl{dateien: dateien, typ: typ, ok: true}
			}
			return javaAufl{mehrdeutig: true}
		}
		teile := strings.SplitN(name, ".", 2)
		kopf := r.javaTypAufloesen(d, teile[0])
		if kopf.mehrdeutig {
			return javaAufl{mehrdeutig: true}
		}
		if kopf.ok {
			voll := kopf.typ + "." + teile[1]
			var dateien []string
			for _, f := range kopf.dateien {
				if r.javaHatTyp(f, voll) {
					dateien = haengeEindeutig(dateien, f)
				}
			}
			if len(dateien) == 1 {
				return javaAufl{dateien: dateien, typ: voll, ok: true}
			}
			if len(dateien) > 1 {
				return javaAufl{mehrdeutig: true}
			}
		}
		return javaAufl{}
	}
	// eigene Datei (Toptyp bevorzugt)
	var eigene []string
	for _, s := range d.symbole {
		if !javaIstTypArt(s.art) {
			continue
		}
		if s.voll() == name || strings.HasSuffix(s.voll(), "."+name) {
			eigene = haengeEindeutig(eigene, s.voll())
		}
	}
	for _, t := range eigene {
		if t == name {
			return javaAufl{dateien: []string{d.pfad}, typ: name, ok: true}
		}
	}
	if len(eigene) == 1 {
		return javaAufl{dateien: []string{d.pfad}, typ: eigene[0], ok: true}
	}
	if len(eigene) > 1 {
		return javaAufl{mehrdeutig: true}
	}
	// explizite Einzelimporte
	type fund struct {
		dateien []string
		typ     string
	}
	var expl []fund
	for _, imp := range d.importe {
		if imp.statisch || imp.stern {
			continue
		}
		letzt := imp.ziel
		if i := strings.LastIndex(letzt, "."); i >= 0 {
			letzt = letzt[i+1:]
		}
		if letzt != name {
			continue
		}
		dateien, typ, ok := r.javaTypDateien(imp.ziel)
		if !ok {
			continue
		}
		if len(dateien) > 1 {
			return javaAufl{mehrdeutig: true}
		}
		expl = append(expl, fund{dateien: dateien, typ: typ})
	}
	if len(expl) > 0 {
		erste := expl[0]
		for _, e := range expl[1:] {
			if e.typ != erste.typ || strings.Join(e.dateien, "\x00") != strings.Join(erste.dateien, "\x00") {
				return javaAufl{mehrdeutig: true}
			}
		}
		return javaAufl{dateien: erste.dateien, typ: erste.typ, ok: true}
	}
	// gleiches Paket
	if d.paket != "" {
		if files := r.javaTypen[d.paket+"."+name]; len(files) > 0 {
			if len(files) == 1 {
				return javaAufl{dateien: []string{files[0]}, typ: name, ok: true}
			}
			return javaAufl{mehrdeutig: true}
		}
	}
	// Wildcard-Importe (Paket oder verschachtelter Typ)
	wild := map[string]string{} // Datei -> Typname
	for _, imp := range d.importe {
		if imp.statisch || !imp.stern {
			continue
		}
		if files := r.javaTypen[imp.ziel+"."+name]; len(files) > 0 {
			for _, f := range files {
				wild[f] = name
			}
			continue
		}
		if dateien, typ, ok := r.javaTypDateien(imp.ziel); ok {
			voll := typ + "." + name
			for _, f := range dateien {
				if r.javaHatTyp(f, voll) {
					wild[f] = voll
				}
			}
		}
	}
	if len(wild) == 1 {
		for f, typ := range wild {
			return javaAufl{dateien: []string{f}, typ: typ, ok: true}
		}
	}
	if len(wild) > 1 {
		return javaAufl{mehrdeutig: true}
	}
	return javaAufl{}
}

func (r *repo) javaHatTyp(pfad, voll string) bool {
	d, err := lies(pfad)
	if err != nil || d == nil {
		return false
	}
	for _, s := range d.symbole {
		if javaIstTypArt(s.art) && s.voll() == voll {
			return true
		}
	}
	return false
}

// javaStatZiel: Ziel eines statischen Imports (member "" bei .*).
type javaStatZiel struct {
	dateien []string
	typ     string
	member  string
}

// javaTypSupertypes: Obertypen (extends/implements) eines aufgeloesten Typs,
// rekursiv, ohne Zyklen.
func (r *repo) javaTypSupertypes(d *datei, aufl javaAufl) []javaAufl {
	var out []javaAufl
	gesehen := map[string]bool{}
	var sammeln func(d *datei, aufl javaAufl)
	sammeln = func(d *datei, aufl javaAufl) {
		for _, f := range aufl.dateien {
			schluessel := f + "\x00" + aufl.typ
			if gesehen[schluessel] {
				continue
			}
			gesehen[schluessel] = true
			fd, err := lies(f)
			if err != nil || fd == nil {
				continue
			}
			for i := range fd.symbole {
				s := &fd.symbole[i]
				if !javaIstTypArt(s.art) || s.voll() != aufl.typ {
					continue
				}
				for _, name := range javaSupertypeNamen(fd, s) {
					sup := r.javaTypAufloesen(fd, name)
					if !sup.ok {
						continue
					}
					out = append(out, sup)
					sammeln(fd, sup)
				}
			}
		}
	}
	sammeln(d, aufl)
	return out
}

func javaTypKnotenArt(kind string) bool {
	switch kind {
	case "class_declaration", "interface_declaration", "enum_declaration",
		"record_declaration", "annotation_type_declaration":
		return true
	}
	return false
}

func javaTypKnoten(node *ts.Node, s *symbol) *ts.Node {
	if node == nil {
		return nil
	}
	if javaTypKnotenArt(node.Kind()) && node.StartByte() == s.startByte && node.EndByte() == s.endByte {
		return node
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		if c := node.NamedChild(i); c != nil {
			if fund := javaTypKnoten(c, s); fund != nil {
				return fund
			}
		}
	}
	return nil
}

func javaTypeNamenIn(node *ts.Node, src []byte, out *[]string) {
	if node == nil {
		return
	}
	switch node.Kind() {
	case "type_identifier", "scoped_type_identifier":
		*out = append(*out, node.Utf8Text(src))
		return
	case "type_arguments":
		return
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		javaTypeNamenIn(node.NamedChild(i), src, out)
	}
}

// javaSupertypeNamen: Typnamen aus superclass, super_interfaces, extends_interfaces.
func javaSupertypeNamen(d *datei, s *symbol) []string {
	decl := javaTypKnoten(d.baum.RootNode(), s)
	if decl == nil {
		return nil
	}
	var out []string
	for i := uint(0); i < decl.NamedChildCount(); i++ {
		c := decl.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Kind() {
		case "superclass", "super_interfaces", "extends_interfaces":
			javaTypeNamenIn(c, d.src, &out)
		}
	}
	return out
}

func (r *repo) javaStatischeImporte(d *datei) []javaStatZiel {
	var out []javaStatZiel
	for _, imp := range d.importe {
		if !imp.statisch {
			continue
		}
		ziel, member := imp.ziel, ""
		if !imp.stern {
			i := strings.LastIndex(ziel, ".")
			if i < 0 {
				continue
			}
			member = ziel[i+1:]
			ziel = ziel[:i]
		}
		dateien, typ, ok := r.javaTypDateien(ziel)
		if !ok {
			continue
		}
		out = append(out, javaStatZiel{dateien: dateien, typ: typ, member: member})
	}
	return out
}

// javaUmschliessendeTypen: volle Typnamen, die den Knoten umschliessen
// (innerster zuerst, jeweils mit Elternpraefixen).
func javaUmschliessendeTypen(d *datei, node *ts.Node) []string {
	if node == nil {
		return nil
	}
	pos := node.StartByte()
	var innen []symbol
	for _, s := range d.symbole {
		if !javaIstTypArt(s.art) {
			continue
		}
		if s.startByte <= pos && pos < s.endByte {
			innen = append(innen, s)
		}
	}
	sort.Slice(innen, func(i, j int) bool {
		return innen[i].endByte-innen[i].startByte < innen[j].endByte-innen[j].startByte
	})
	var out []string
	add := func(v string) {
		for _, x := range out {
			if x == v {
				return
			}
		}
		out = append(out, v)
	}
	for _, s := range innen {
		for p := s.voll(); p != ""; {
			add(p)
			if i := strings.LastIndex(p, "."); i >= 0 {
				p = p[:i]
			} else {
				p = ""
			}
		}
	}
	return out
}

func javaInnersterTyp(d *datei, pos uint) *symbol {
	var best *symbol
	for i := range d.symbole {
		s := &d.symbole[i]
		if !javaIstTypArt(s.art) || pos < s.startByte || pos >= s.endByte {
			continue
		}
		if best == nil || s.endByte-s.startByte < best.endByte-best.startByte {
			best = s
		}
	}
	return best
}

func javaInDateien(dateien []string, pfad string) bool {
	for _, f := range dateien {
		if f == pfad {
			return true
		}
	}
	return false
}

func javaLetzterTeil(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

func javaIstDottedText(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c == '.' || c == '$' || c >= '0' && c <= '9' ||
			c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// javaDottedPrefix: Punktkette von aussen bis einschliesslich node (a in a.b -> "a").
func javaDottedPrefix(d *datei, node *ts.Node) string {
	if node == nil {
		return ""
	}
	outer := node
	for p := node.Parent(); p != nil; p = p.Parent() {
		k := p.Kind()
		if k != "field_access" && k != "scoped_identifier" && k != "scoped_type_identifier" {
			break
		}
		if !javaIstDottedText(p.Utf8Text(d.src)) {
			break
		}
		outer = p
	}
	if !javaIstDottedText(outer.Utf8Text(d.src)) || node.EndByte() < outer.StartByte() || node.EndByte() > outer.EndByte() {
		return node.Utf8Text(d.src)
	}
	return string(d.src[outer.StartByte():node.EndByte()])
}

// javaExprErg: Ergebnis der Auswertung eines Ausdrucks als Typ oder Wert.
type javaExprErg struct {
	aufl javaAufl
	wert bool
	qual string
}

func (r *repo) javaExprTyp(d *datei, expr *ts.Node) javaExprErg {
	if expr == nil {
		return javaExprErg{wert: true, qual: "?"}
	}
	switch expr.Kind() {
	case "this":
		if s := javaInnersterTyp(d, expr.StartByte()); s != nil {
			return javaExprErg{aufl: javaAufl{dateien: []string{d.pfad}, typ: s.voll(), ok: true}}
		}
		return javaExprErg{wert: true, qual: "this"}
	case "identifier":
		txt := expr.Utf8Text(d.src)
		if txt == "super" {
			return javaExprErg{wert: true, qual: "super"}
		}
		aufl := r.javaTypAufloesen(d, txt)
		if aufl.ok || aufl.mehrdeutig {
			return javaExprErg{aufl: aufl}
		}
		return javaExprErg{wert: true, qual: txt}
	case "field_access", "scoped_identifier", "scoped_type_identifier":
		txt := expr.Utf8Text(d.src)
		if javaIstDottedText(txt) {
			aufl := r.javaTypAufloesen(d, txt)
			if aufl.ok || aufl.mehrdeutig {
				return javaExprErg{aufl: aufl}
			}
			if strings.Contains(txt, ".") {
				return javaExprErg{wert: true, qual: "?"}
			}
			return javaExprErg{wert: true, qual: txt}
		}
		return javaExprErg{wert: true, qual: "?"}
	}
	return javaExprErg{wert: true, qual: "?"}
}

func (r *repo) javaTypZiele(z zuordnung, kands []kandidat, aufl javaAufl) zuordnung {
	for i, k := range kands {
		if javaIstTypArt(k.s.art) && k.s.voll() == aufl.typ && javaInDateien(aufl.dateien, k.pfad) {
			z.ziele = append(z.ziele, i)
		}
	}
	z.exakt = len(z.ziele) > 0
	return z
}

// javaMitgliedZiele: Kandidaten im Typ aufl (Methoden, Felder, Konstanten).
func javaMitgliedZiele(kands []kandidat, aufl javaAufl, nurMethoden bool) []int {
	var out []int
	for i, k := range kands {
		if k.s.parent == "" || k.s.art == "constructor" {
			continue
		}
		if nurMethoden && k.s.art != "method" {
			continue
		}
		if k.s.parent == aufl.typ && javaInDateien(aufl.dateien, k.pfad) {
			out = append(out, i)
		}
	}
	return out
}

// javaAlleMitglieder: alle Mitglieds-Kandidaten (fuer unbekannte Werte).
func javaAlleMitglieder(kands []kandidat, nurMethoden bool) []int {
	var out []int
	for i, k := range kands {
		if k.s.parent == "" || k.s.art == "constructor" {
			continue
		}
		if nurMethoden && k.s.art != "method" {
			continue
		}
		out = append(out, i)
	}
	return out
}

func (r *repo) javaTypZuordnung(kands []kandidat, aufl javaAufl) zuordnung {
	z := zuordnung{}
	if aufl.mehrdeutig {
		z.qual = "?"
		for i, k := range kands {
			if javaIstTypArt(k.s.art) {
				z.ziele = append(z.ziele, i)
			}
		}
		return z
	}
	for i, k := range kands {
		if javaIstTypArt(k.s.art) && k.s.voll() == aufl.typ && javaInDateien(aufl.dateien, k.pfad) {
			z.ziele = append(z.ziele, i)
		}
	}
	z.exakt = len(z.ziele) > 0
	return z
}

func (r *repo) javaEmpfaengerZuordnung(d *datei, empf *ts.Node, kands []kandidat, nurMethoden bool) zuordnung {
	erg := r.javaExprTyp(d, empf)
	if erg.aufl.mehrdeutig {
		return zuordnung{qual: "?", ziele: javaAlleMitglieder(kands, nurMethoden)}
	}
	if erg.aufl.ok {
		z := zuordnung{}
		aufls := append([]javaAufl{erg.aufl}, r.javaTypSupertypes(d, erg.aufl)...)
		gesehen := map[int]bool{}
		for _, a := range aufls {
			for _, i := range javaMitgliedZiele(kands, a, nurMethoden) {
				if !gesehen[i] {
					gesehen[i] = true
					z.ziele = append(z.ziele, i)
				}
			}
		}
		sort.Ints(z.ziele)
		z.exakt = len(z.ziele) > 0
		if empf.Kind() == "this" {
			z.qual = "self"
		}
		return z
	}
	z := zuordnung{qual: "?", ziele: javaAlleMitglieder(kands, nurMethoden)}
	if erg.qual == "this" {
		z.qual = "self"
	} else if erg.qual != "" && erg.qual != "?" {
		z.qual = erg.qual
	}
	return z
}

// javaAufrufName: ist node der Callee-Name des Aufrufknotens p?
func javaAufrufName(sp *sprache, p, node *ts.Node) bool {
	if p.Kind() == "method_reference" {
		// letztes benanntes Kind ist der Membername (T::m)
		if n := p.NamedChildCount(); n > 0 {
			letzt := p.NamedChild(n - 1)
			if letzt != nil && gleich(letzt, node) {
				return true
			}
		}
		return false
	}
	if f, ok := sp.aufrufFeld[p.Kind()]; ok {
		fn := p.ChildByFieldName(f)
		return fn != nil && gleich(fn, node)
	}
	return false
}

// javaMethodRefEmpfaenger: Ausdruck vor :: einer Methodenreferenz.
func javaMethodRefEmpfaenger(p, name *ts.Node) *ts.Node {
	for i := uint(0); i < p.NamedChildCount(); i++ {
		c := p.NamedChild(i)
		if c == nil || gleich(c, name) {
			continue
		}
		if c.EndByte() <= name.StartByte() {
			return c
		}
	}
	return nil
}

// javaFieldAccessFeld: Membername (rechts vom Punkt) eines field_access.
func javaFieldAccessFeld(p *ts.Node) *ts.Node {
	if f := p.ChildByFieldName("field"); f != nil {
		return f
	}
	for i := int(p.NamedChildCount()) - 1; i >= 0; i-- {
		if c := p.NamedChild(uint(i)); c != nil {
			return c
		}
	}
	return nil
}

func (r *repo) zuordnenJava(d *datei, node *ts.Node, kands []kandidat) zuordnung {
	if node == nil {
		return zuordnung{qual: "?"}
	}
	p := node.Parent()
	if p != nil && d.sp.aufruf[p.Kind()] && javaAufrufName(d.sp, p, node) {
		var empf *ts.Node
		if p.Kind() == "method_invocation" {
			empf = p.ChildByFieldName("object")
		} else {
			empf = javaMethodRefEmpfaenger(p, node)
		}
		if empf == nil {
			return r.javaUnqualifiziert(d, node, kands, true)
		}
		return r.javaEmpfaengerZuordnung(d, empf, kands, true)
	}
	// Feldzugriff a.b: b kann auch Teil eines Typnamens sein (p1.Konto)
	if p != nil && p.Kind() == "field_access" {
		if feld := javaFieldAccessFeld(p); feld != nil && gleich(feld, node) {
			if aufl := r.javaTypAufloesen(d, javaDottedPrefix(d, node)); aufl.ok || aufl.mehrdeutig {
				return r.javaTypZuordnung(kands, aufl)
			}
			if obj := p.ChildByFieldName("object"); obj != nil {
				return r.javaEmpfaengerZuordnung(d, obj, kands, false)
			}
			return zuordnung{qual: "?"}
		}
	}
	if aufl := r.javaTypAufloesen(d, javaDottedPrefix(d, node)); aufl.ok || aufl.mehrdeutig {
		return r.javaTypZuordnung(kands, aufl)
	}
	return r.javaUnqualifiziert(d, node, kands, false)
}

func (r *repo) javaUnqualifiziert(d *datei, node *ts.Node, kands []kandidat, nurMethoden bool) zuordnung {
	z := zuordnung{}
	umschliessend := map[string]bool{}
	for _, t := range javaUmschliessendeTypen(d, node) {
		umschliessend[t] = true
	}
	stat := r.javaStatischeImporte(d)
	for i, k := range kands {
		if nurMethoden && k.s.art != "method" {
			continue
		}
		if k.s.parent == "" {
			continue
		}
		if k.pfad == d.pfad && umschliessend[k.s.parent] {
			z.ziele = append(z.ziele, i)
			continue
		}
		for _, st := range stat {
			if st.member != "" && st.member != k.s.name {
				continue
			}
			if k.s.parent == st.typ && javaInDateien(st.dateien, k.pfad) {
				z.ziele = append(z.ziele, i)
				break
			}
		}
	}
	z.exakt = len(z.ziele) > 0
	return z
}
