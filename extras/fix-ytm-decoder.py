from pathlib import Path

p_dec = Path("decipher.go")
raw_dec = p_dec.read_bytes()
nl = b"\r\n" if b"\r\n" in raw_dec else b"\n"

old_dec = (
    b'\tpath := string(playerScriptPath.Find(html))' + nl +
    b'\tif path == "" {' + nl +
    b'\t\treturn "", errors.New("player script missing")' + nl +
    b'\t}' + nl +
    b'\tdata, err := read("https://youtube.com"+path, 8<<20)' + nl +
    b'\treturn string(data), err'
)

new_dec = (
    b'\tpath := string(playerScriptPath.Find(html))' + nl +
    b'\tif path == "" {' + nl +
    b'\t\treturn "", errors.New("player script missing")' + nl +
    b'\t}' + nl +
    b'\tif parts := strings.Split(path, "/"); len(parts) > 3 && parts[1] == "s" && parts[2] == "player" && parts[3] != "" {' + nl +
    b'\t\tif tvData, tvErr := read("https://youtube.com"+parts[3]+"/tv-player-ias.vflset/tv-player-ias.js", 8<<20); tvErr == nil {' + nl +
    b'\t\t\treturn string(tvData), nil' + nl +
    b'\t\t}' + nl +
    b'\t}' + nl +
    b'\tdata, err := read("https://youtube.com"+path, 8<<20)' + nl +
    b'\treturn string(data), err'
)

assert old_dec in raw_dec, "Pattern not found in decipher.go"
p_dec.write_bytes(raw_dec.replace(old_dec, new_dec, 1))

p_prog = Path("player_program.go")
raw_prog = p_prog.read_bytes()
assert b"if len(source) > 4<<20 {" in raw_prog, "Pattern not found in player_program.go"
p_prog.write_bytes(raw_prog.replace(b"if len(source) > 4<<20 {", b"if len(source) > 8<<20 {", 1))
print("Applied YouTube tv-player-ias decoder fix.")
