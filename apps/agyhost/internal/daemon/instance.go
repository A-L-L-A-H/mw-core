package daemon

import "hash/fnv"

func PipeName(sid string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(sid))
	return "agy-host-" + fmtHash(h.Sum64()) + "-v1"
}

func fmtHash(v uint64) string {
	const hex = "0123456789abcdef"
	var out [16]byte
	for i := 0; i < 16; i++ {
		out[15-i] = hex[v&0xf]
		v >>= 4
	}
	return string(out[:])
}
