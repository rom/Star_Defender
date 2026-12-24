package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"stardefender/internal/level"
)

const webDir = "../../web/"

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var letters = regexp.MustCompile(`\p{L}{2}`)

// shows lists the client's functions that put text on the screen, with the
// arguments that hold it.
var shows = map[string][]int{"text": {0}, "textFit": {0}, "banner": {0, 1}, "say": {2}}

// clientTexts returns the texts the client passes to tr, mark and status, and
// reports text that is shown without them.
func clientTexts(t *testing.T, dir string, used map[string]string) {
	files, _ := filepath.Glob(dir + "/*.go")
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := ""
			switch x := call.Fun.(type) {
			case *ast.Ident:
				fn = x.Name
			case *ast.SelectorExpr:
				fn = x.Sel.Name
			}
			arg := -1
			switch fn {
			case "tr", "mark":
				arg = 0
			case "status":
				arg = 1
			}
			if arg >= 0 && arg < len(call.Args) {
				if s, ok := literal(call.Args[arg]); ok {
					used[s] = filepath.Base(name)
				}
			}
			for _, i := range shows[fn] {
				if i < len(call.Args) {
					bare(call.Args[i], func(s string, pos token.Pos) {
						t.Errorf("%s: %q is shown without tr", fset.Position(pos), s)
					})
				}
			}
			return true
		})
	}
}

func literal(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(l.Value)
	return s, err == nil
}

// bare finds words in a string expression, leaving calls such as tr alone.
func bare(e ast.Expr, found func(string, token.Pos)) {
	if b, ok := e.(*ast.BinaryExpr); ok {
		bare(b.X, found)
		bare(b.Y, found)
	} else if s, ok := literal(e); ok && letters.MatchString(s) {
		found(s, e.Pos())
	}
}

// pageTexts returns the texts in index.html, by the same rules as readPage()
// in web/js/i18n.js.
func pageTexts(html string, used map[string]string) {
	add := func(s string) {
		s = strings.Join(strings.Fields(s), " ")
		if letters.MatchString(s) {
			used[s] = "index.html"
		}
	}
	for _, m := range regexp.MustCompile(`\bt\('((?:[^'\\]|\\.)*)'`).FindAllStringSubmatch(html, -1) {
		used[m[1]] = "index.html"
	}
	_, html, _ = strings.Cut(html, "<body>")
	html = regexp.MustCompile(`(?s)<!--.*?-->|<script.*?</script>`).ReplaceAllString(html, "")
	html = regexp.MustCompile(`<\w+[^>]*translate="no"[^>]*>[^<]*</\w+>`).ReplaceAllString(html, "")
	for _, m := range regexp.MustCompile(`\s(?:aria-label|title|placeholder|alt)="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		add(m[1])
	}
	for _, s := range regexp.MustCompile(`<[^>]*>`).Split(html, -1) {
		add(s)
	}
}

// swedishTexts reads web/js/lang/sv.js: one 'English': 'Swedish' per line.
func swedishTexts(t *testing.T, src string) map[string]string {
	sv := map[string]string{}
	line := regexp.MustCompile(`^  '((?:[^'\\]|\\.)*)': '((?:[^'\\]|\\.)*)',$`)
	for i, l := range strings.Split(src, "\n") {
		if !strings.HasPrefix(l, "  '") {
			continue
		}
		m := line.FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("sv.js:%d: cannot read %q", i+1, l)
		}
		key := strings.ReplaceAll(m[1], `\'`, "'")
		if _, twice := sv[key]; twice {
			t.Errorf("sv.js:%d: %q is there twice", i+1, key)
		}
		sv[key] = strings.ReplaceAll(m[2], `\'`, "'")
	}
	return sv
}

// Every text the game shows must have a Swedish translation.
func TestSwedish(t *testing.T) {
	used := map[string]string{}
	clientTexts(t, "../client", used)
	pageTexts(readFile(t, webDir+"index.html"), used)
	for _, l := range level.Builtin() {
		used[l.Name] = "builtin.go"
	}
	for _, e := range level.EnemyTypes {
		used[e] = "level.go"
	}
	for _, s := range levelErrors(t) {
		used[s] = "level.go"
	}
	for _, m := range regexp.MustCompile(`errors\.New\("([^"]+)"`).FindAllStringSubmatch(readFile(t, "store.go"), -1) {
		used[m[1]] = "store.go"
	}
	for _, m := range regexp.MustCompile(`fail\(w, [\w.]+, "([^"]+)"`).FindAllStringSubmatch(readFile(t, "api.go"), -1) {
		used[m[1]] = "api.go"
	}
	if len(used) < 100 {
		t.Fatalf("found only %d texts", len(used))
	}

	sv := swedishTexts(t, readFile(t, webDir+"js/lang/sv.js"))
	marks := func(s string) string {
		m := regexp.MustCompile(`\{\w+\}`).FindAllString(s, -1)
		slices.Sort(m)
		return strings.Join(m, " ")
	}
	for s, where := range used {
		if v, ok := sv[s]; !ok || v == "" {
			t.Errorf("%s: no Swedish text for %q", where, s)
		} else if marks(v) != marks(s) {
			t.Errorf("placeholders differ: %q and %q", s, v)
		}
	}
	for s := range sv {
		if _, ok := used[s]; !ok {
			t.Errorf("sv.js: %q is not used", s)
		}
	}
}

// levelErrors returns the messages of Validate that the level editor can show.
func levelErrors(t *testing.T) []string {
	var out []string
	for _, spoil := range []func(l *level.Level){
		func(l *level.Level) { l.Name = "" },
		func(l *level.Level) { l.Author = strings.Repeat("a", 99) },
		func(l *level.Level) { l.Terrain = l.Terrain[:10] },
		func(l *level.Level) { l.Terrain[3] = 9999 },
		func(l *level.Level) { l.Colonists = make([]float64, level.MaxColonists+1) },
		func(l *level.Level) { l.Colonists[0] = -1 },
		func(l *level.Level) { l.Entities = make([]level.Entity, level.MaxEntities+1) },
		func(l *level.Level) { l.Entities[0].X = -1 },
		func(l *level.Level) { l.Waves = make([]level.Wave, level.MaxWaves+1) },
		func(l *level.Level) { l.Waves[0].Count = 0 },
		func(l *level.Level) { l.Waves[0].Time = -1 },
		func(l *level.Level) { l.Entities, l.Waves = nil, nil },
		func(l *level.Level) { l.Speed = 99 },
		func(l *level.Level) { l.Aggression = 99 },
		func(l *level.Level) { l.Hue = 999 },
	} {
		l := level.Builtin()[0].Clone()
		spoil(&l)
		err := l.Validate()
		if err == nil {
			t.Fatal("a spoiled level is valid")
		}
		out = append(out, err.Error())
	}
	return out
}
