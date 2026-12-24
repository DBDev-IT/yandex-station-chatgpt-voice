import re
from pathlib import Path

p_dec = Path("decipher.go")
text_dec = p_dec.read_text(encoding="utf-8")

if '"strings"' not in text_dec:
    text_dec, imp_count = re.subn(r'import\s*\(\r?\n', 'import (\n\t"strings"\n', text_dec, count=1)
    assert imp_count == 1, "Could not inject strings import in decipher.go"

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
    orig = m.group(0)
    tail = "\n".join(orig.splitlines()[-2:])
    return (
        f'{ind}path := string(playerScriptPath.Find(html))\n'
        f'{ind}if path == "" {{\n'
        f'{ind}\treturn "", errors.New("player script missing")\n'
        f'{ind}}}\n'
        f'{ind}if parts := strings.Split(path, "/"); len(parts) > 3 && parts[1] == "s" && parts[2] == "player" && parts[3] != "" {{\n'
        f'{ind}\tif tvData, tvErr := read("https://youtube.com"+parts[3]+"/tv-player-ias.vflset/tv-player-ias.js", 8<<20); tvErr == nil {{\n'
        f'{ind}\t\treturn string(tvData), nil\n'
        f'{ind}\t}}\n'
        f'{ind}}}\n'
        f'{tail}'
    )

new_dec, count = pattern.subn(repl, text_dec, count=1)
assert count == 1, "Pattern not found in decipher.go"
p_dec.write_text(new_dec, encoding="utf-8")

p_prog = Path("player_program.go")
text_prog = p_prog.read_text(encoding="utf-8")
assert "if len(source) > 4<<20 {" in text_prog, "Pattern not found in player_program.go"
p_prog.write_text(text_prog.replace("if len(source) > 4<<20 {", "if len(source) > 8<<20 {", 1), encoding="utf-8")
print("Applied YouTube tv-player-ias decoder fix with strings import.")
