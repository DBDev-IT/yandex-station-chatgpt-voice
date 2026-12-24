import re
from pathlib import Path

p_dec = Path("decipher.go")
text_dec = p_dec.read_text(encoding="utf-8")

if '"strings"' not in text_dec:
    text_dec, imp_count = re.subn(r'import\s*\(\r?\n', 'import (\n\t"strings"\n', text_dec, count=1)
    assert imp_count == 1

pattern = re.compile(
    r'(?P<indent>[ \t]*)path := string\(playerScriptPath\.Find\(html\)\)\r?\n'
    r'(?P=indent)if path == "" \{\r?\n'
    r'(?P=indent)[ \t]*return "", errors\.New\("player script missing"\)\r?\n'
    r'(?P=indent)\}\r?\n'
    r'(?P=indent)data, err := read\("https://(?:www\.)?youtube\.com"\s*\+\s*path,\s*[^\)]+\)\r?\n'
    r'(?P=indent)return string\(data\), err'
)

def repl(m):
    ind = m.group("indent")
    tail = "\n".join(m.group(0).splitlines()[-2:])
    tv_url = '"https://www.youtube.com" + "/s/player/" + parts[3] + "/tv-player-ias.vflset/tv-player-ias.js"'
    return (
        f'{ind}path := string(playerScriptPath.Find(html))\n'
        f'{ind}if path == "" {{\n'
        f'{ind}\treturn "", errors.New("player script missing")\n'
        f'{ind}}}\n'
        f'{ind}if parts := strings.Split(path, "/"); len(parts) > 3 && parts[1] == "s" && parts[2] == "player" && parts[3] != "" {{\n'
        f'{ind}\tif tvData, tvErr := read({tv_url}, 8<<20); tvErr == nil {{\n'
        f'{ind}\t\treturn string(tvData), nil\n'
        f'{ind}\t}}\n'
        f'{ind}}}\n'
        f'{tail}'
    )

new_dec, count = pattern.subn(repl, text_dec, count=1)
assert count == 1
p_dec.write_text(new_dec, encoding="utf-8")

p_prog = Path("player_program.go")
text_prog = p_prog.read_text(encoding="utf-8")
for mod in ('"fmt"', '"strconv"'):
    if mod not in text_prog:
        text_prog, _ = re.subn(r'import\s*\(\r?\n', f'import (\n\t{mod}\n', text_prog, count=1)

text_prog = text_prog.replace("if len(source) > 4<<20 {", "if len(source) > 8<<20 {", 1)

helper_code = """
func unquoteJSLiteral(raw string) (string, bool) {
\tif len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\\'' && raw[len(raw)-1] == '\\'')) {
\t\treturn raw[1 : len(raw)-1], true
\t}
\treturn "", false
}

func extractPlayerStringTables(body *js.BlockStmt) map[string][]string {
\ttables := map[string][]string{}
\tfor _, stmt := range body.List {
\t\tdecl, ok := stmt.(*js.VarDecl)
\t\tif !ok {
\t\t\tcontinue
\t\t}
\t\tfor _, binding := range decl.List {
\t\t\tv, ok := binding.Binding.(*js.Var)
\t\t\tif !ok || binding.Default == nil {
\t\t\t\tcontinue
\t\t\t}
\t\t\tcall, ok := ungroupPlayer(binding.Default).(*js.CallExpr)
\t\t\tif !ok || len(call.Args.List) != 1 {
\t\t\t\tcontinue
\t\t\t}
\t\t\tdot, ok := ungroupPlayer(call.X).(*js.DotExpr)
\t\t\tif !ok || func() string { if v, ok := ungroupPlayer(dot.Y).(*js.Var); ok { return string(v.Data) }; return "" }() != "split" {
\t\t\t\tcontinue
\t\t\t}
\t\t\tblobLit, ok := ungroupPlayer(dot.X).(*js.LiteralExpr)
\t\t\tif !ok {
\t\t\t\tcontinue
\t\t\t}
\t\t\tsepLit, ok := ungroupPlayer(call.Args.List[0].Value).(*js.LiteralExpr)
\t\t\tif !ok {
\t\t\t\tcontinue
\t\t\t}
\t\t\tblob, ok1 := unquoteJSLiteral(string(blobLit.Data))
\t\t\tsep, ok2 := unquoteJSLiteral(string(sepLit.Data))
\t\t\tif ok1 && ok2 && sep != "" {
\t\t\t\ttables[string(v.Data)] = strings.Split(blob, sep)
\t\t\t}
\t\t}
\t}
\treturn tables
}

func resolvePlayerString(expr js.IExpr, tables map[string][]string) string {
\texpr = ungroupPlayer(expr)
\tif lit, ok := expr.(*js.LiteralExpr); ok {
\t\tif s, ok := unquoteJSLiteral(string(lit.Data)); ok {
\t\t\treturn s
\t\t}
\t}
\tif idx, ok := expr.(*js.IndexExpr); ok {
\t\tif v, ok := ungroupPlayer(idx.X).(*js.Var); ok {
\t\t\tif numLit, ok := ungroupPlayer(idx.Y).(*js.LiteralExpr); ok {
\t\t\t\tif n, err := strconv.Atoi(string(numLit.Data)); err == nil && n >= 0 {
\t\t\t\t\tif arr, exists := tables[string(v.Data)]; exists && n < len(arr) {
\t\t\t\t\t\treturn arr[n]
\t\t\t\t\t}
\t\t\t\t}
\t\t\t}
\t\t}
\t}
\treturn ""
}

func matchAlrSetCall(expr js.IExpr, tables map[string][]string) bool {
\tcall, ok := ungroupPlayer(expr).(*js.CallExpr)
\tif !ok || call.Optional || len(call.Args.List) != 2 {
\t\treturn false
\t}
\tvar object js.IExpr
\tswitch member := ungroupPlayer(call.X).(type) {
\tcase *js.DotExpr:
\t\tif member.Optional {
\t\t\treturn false
\t\t}
\t\tobject = member.X
\tcase *js.IndexExpr:
\t\tif member.Optional {
\t\t\treturn false
\t\t}
\t\tobject = member.X
\tdefault:
\t\treturn false
\t}
\tif _, ok := ungroupPlayer(object).(*js.Var); !ok {
\t\treturn false
\t}
\treturn resolvePlayerString(call.Args.List[0].Value, tables) == "alr" &&
\t\tresolvePlayerString(call.Args.List[1].Value, tables) == "yes"
}
"""

text_prog = text_prog.replace("func preprocessPlayer(source string) (string, error) {", helper_code + "\nfunc preprocessPlayer(source string) (string, error) {", 1)

old_cand = """\tnames := []string{}
\tcandidate := func(name js.IExpr, function *js.FuncDecl) {
\t\tif function.Async {
\t\t\treturn
\t\t}
\t\tfor _, statement := range function.Body.List {
\t\t\texpression, ok := statement.(*js.ExprStmt)
\t\t\tif !ok {
\t\t\t\tcontinue
\t\t\t}
\t\t\tcall, ok := ungroupPlayer(expression.Value).(*js.CallExpr)
\t\t\tif !ok || call.Optional || len(call.Args.List) != 2 {
\t\t\t\tcontinue
\t\t\t}
\t\t\tvar object js.IExpr
\t\t\tswitch member := ungroupPlayer(call.X).(type) {
\t\t\tcase *js.DotExpr:
\t\t\t\tif member.Optional {
\t\t\t\t\tcontinue
\t\t\t\t}
\t\t\t\tobject = member.X
\t\t\tcase *js.IndexExpr:
\t\t\t\tif member.Optional {
\t\t\t\t\tcontinue
\t\t\t\t}
\t\t\t\tobject = member.X
\t\t\tdefault:
\t\t\t\tcontinue
\t\t\t}
\t\t\tif _, ok := ungroupPlayer(object).(*js.Var); !ok {
\t\t\t\tcontinue
\t\t\t}
\t\t\tfirst, ok := call.Args.List[0].Value.(*js.LiteralExpr)
\t\t\tif !ok || (string(first.Data) != "'alr'" && string(first.Data) != `"alr"`) {
\t\t\t\tcontinue
\t\t\t}
\t\t\tsecond, ok := call.Args.List[1].Value.(*js.LiteralExpr)
\t\t\tif !ok || (string(second.Data) != "'yes'" && string(second.Data) != `"yes"`) {
\t\t\t\tcontinue
\t\t\t}
\t\t\tvar text strings.Builder
\t\t\tname.JS(&text)
\t\t\tnames = append(names, text.String())
\t\t\treturn
\t\t}
\t}"""

new_cand = """\ttables := extractPlayerStringTables(body)
\tnames := []string{}
\tcandidate := func(name js.IExpr, function *js.FuncDecl) {
\t\tif function.Async {
\t\t\treturn
\t\t}
\t\tfor _, statement := range function.Body.List {
\t\t\texpression, ok := statement.(*js.ExprStmt)
\t\t\tif !ok {
\t\t\t\tcontinue
\t\t\t}
\t\t\tmatched := matchAlrSetCall(expression.Value, tables)
\t\t\tif !matched {
\t\t\t\tif comma, ok := ungroupPlayer(expression.Value).(*js.CommaExpr); ok {
\t\t\t\t\tfor _, item := range comma.List {
\t\t\t\t\t\tif matchAlrSetCall(item, tables) {
\t\t\t\t\t\t\tmatched = true
\t\t\t\t\t\t\tbreak
\t\t\t\t\t\t}
\t\t\t\t\t}
\t\t\t\t}
\t\t\t}
\t\t\tif matched {
\t\t\t\tvar text strings.Builder
\t\t\t\tname.JS(&text)
\t\t\t\tnames = append(names, text.String())
\t\t\t\treturn
\t\t\t}
\t\t}
\t}"""

assert old_cand in text_prog, "old_cand not found"
text_prog = text_prog.replace(old_cand, new_cand, 1)

old_loop = """\t\tcase *js.ExprStmt:
\t\t\tswitch expression := ungroupPlayer(value.Value).(type) {
\t\t\tcase *js.BinaryExpr:
\t\t\t\tif !playerAssignment(expression.Op) {
\t\t\t\t\tcontinue
\t\t\t\t}
\t\t\t\tif function, ok := ungroupPlayer(expression.Y).(*js.FuncDecl); ok && expression.Op == js.EqToken {
\t\t\t\t\tswitch ungroupPlayer(expression.X).(type) {
\t\t\t\t\tcase *js.Var, *js.DotExpr, *js.IndexExpr:
\t\t\t\t\t\tcandidate(expression.X, function)
\t\t\t\t\t}
\t\t\t\t}
\t\t\tcase *js.LiteralExpr:
\t\t\tdefault:
\t\t\t\tcontinue // Do not execute the native player's startup calls.
\t\t\t}"""

new_loop = """\t\tcase *js.ExprStmt:
\t\t\tvar inspect func(js.IExpr)
\t\t\tinspect = func(expr js.IExpr) {
\t\t\t\tswitch e := ungroupPlayer(expr).(type) {
\t\t\t\tcase *js.BinaryExpr:
\t\t\t\t\tif e.Op == js.EqToken {
\t\t\t\t\t\tif function, ok := ungroupPlayer(e.Y).(*js.FuncDecl); ok {
\t\t\t\t\t\t\tswitch ungroupPlayer(e.X).(type) {
\t\t\t\t\t\t\tcase *js.Var, *js.DotExpr, *js.IndexExpr:
\t\t\t\t\t\t\t\tcandidate(e.X, function)
\t\t\t\t\t\t\t}
\t\t\t\t\t\t}
\t\t\t\t\t}
\t\t\t\tcase *js.CommaExpr:
\t\t\t\t\tfor _, item := range e.List {
\t\t\t\t\t\tinspect(item)
\t\t\t\t\t}
\t\t\t\t}
\t\t\t}
\t\t\tswitch expression := ungroupPlayer(value.Value).(type) {
\t\t\tcase *js.BinaryExpr:
\t\t\t\tif !playerAssignment(expression.Op) {
\t\t\t\t\tcontinue
\t\t\t\t}
\t\t\t\tinspect(expression)
\t\t\tcase *js.CommaExpr:
\t\t\t\tinspect(expression)
\t\t\tcase *js.LiteralExpr:
\t\t\tdefault:
\t\t\t\tcontinue
\t\t\t}"""

assert old_loop in text_prog, "old_loop not found"
text_prog = text_prog.replace(old_loop, new_loop, 1)
text_prog = text_prog.replace(
    'if len(names) == 0 {\n\t\treturn "", invalid\n\t}',
    'if len(names) == 0 {\n\t\treturn "", fmt.Errorf("%w (names=0, kept=%d, tables=%d)", invalid, len(kept), len(tables))\n\t}',
    1
)

p_prog.write_text(text_prog, encoding="utf-8")
print("Patched decipher.go and player_program.go cleanly.")
text_dec2 = Path("decipher.go").read_text(encoding="utf-8")
if '"fmt"' not in text_dec2:
    text_dec2, _ = re.subn(r'import\s*\(\r?\n', 'import (\n\t"fmt"\n', text_dec2, count=1)

text_dec2 = text_dec2.replace(
    'ctx, cancel := context.WithTimeout(ctx, 28*time.Second)',
    'ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)',
    1,
)
text_dec2 = text_dec2.replace(
    'player, err := c.playerProgram(ctx, id)',
    'prepCtx, prepCancel := context.WithTimeout(context.Background(), 90*time.Second)\n\t\tdefer prepCancel()\n\t\tplayer, err := c.playerProgram(prepCtx, id)',
    1,
)
text_dec2, start_cnt = re.subn(
    r'if err = cmd\.Start\(\); err != nil \{\r?\n\s*return nil, errors\.New\([^\)]+\)\r?\n\s*\}',
    'if err = cmd.Start(); err != nil {\n\t\treturn nil, fmt.Errorf("resolver start failed (%s): %v", path, err)\n\t}',
    text_dec2,
    count=1,
)
assert start_cnt == 1, "cmd.Start block not found in decipher.go"
Path("decipher.go").write_text(text_dec2, encoding="utf-8")
