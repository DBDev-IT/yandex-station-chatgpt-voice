from pathlib import Path

p_dec = Path("decipher.go")
raw_dec = p_dec.read_bytes()
old_dec = (
    b'\tpath := string(playerScriptPath.Find(html))\n'
    b'\tif path == "" {\n'
    b'\t\treturn "", errors.New("player script missing")\n'
    b'\t}\n'
    b'\tdata, err := read("https://youtube.com"+path, 8<<20)\n'
    b'\treturn string(data), err'
)
new_dec = (
    b'\tpath := string(playerScriptPath.Find(html))\n'
    b'\tif path == "" {\n'
    b'\t\treturn "", errors.New("player script missing")\n'
    b'\t}\n'
    b'\tif parts := strings.Split(path, "/"); len(parts) > 3 && parts[1] == "s" && parts[2] == "player" && parts[3] != "" {\n'
    b'\t\tif tvData, tvErr := read("https://youtube.com"+parts[3]+"/tv-player-ias.vflset/tv-player-ias.js", 8<<20); tvErr == nil {\n'
    b'\t\t\treturn string(tvData), nil\n'
    b'\t\t}\n'
    b'\t}\n'
    b'\tdata, err := read("https://youtube.com"+path, 8<<20)\n'
    b'\treturn string(data), err'
)
assert old_dec in raw_dec, "Pattern not found in decipher.go"
p_dec.write_bytes(raw_dec.replace(old_dec, new_dec, 1))

p_prog = Path("player_program.go")
raw_prog = p_prog.read_bytes()
assert b"if len(source) > 4<<20 {" in raw_prog, "Pattern not found in player_program.go"
p_prog.write_bytes(raw_prog.replace(b"if len(source) > 4<<20 {", b"if len(source) > 8<<20 {", 1))
print("Applied YouTube tv-player-ias decoder fix.")
