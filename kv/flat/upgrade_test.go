package flat

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aperturerobotics/cayley/kv"
)

func TestSepEscape(t *testing.T) {
	k := kv.Key{
		[]byte(`\/aa/b\b/c/d/\`),
		[]byte(`/aa/b\b/c/d/`),
	}
	k2 := KeyUnescape(KeyEscape(k))
	require.Equal(t, k, k2)
}

// referenceUnescape preserves the original decoder as a compatibility oracle.
func referenceUnescape(k Key) kv.Key {
	var (
		k2  kv.Key
		cur Key
	)
	for i := 0; i < len(k); i++ {
		p := k[i]
		if p == esc {
			cur = append(cur, k[i+1])
			i++
			continue
		} else if p == sep {
			k2 = append(k2, cur)
			cur = nil
			continue
		}
		cur = append(cur, p)
	}
	if cur != nil {
		k2 = append(k2, cur)
	}
	return k2
}

// TestKeyUnescapeCompatibility compares separators, arbitrary escapes and nil segments.
func TestKeyUnescapeCompatibility(t *testing.T) {
	// Include empty segments and escaped separators at either boundary.
	for _, k := range []Key{nil, {}, {'/'}, {'/', '/'}, {'a', '/'}, {esc, sep}, {esc, esc}, {esc, 'x'}, {0, sep, 0}} {
		require.Equal(t, referenceUnescape(k), KeyUnescape(k))
	}
	require.Panics(t, func() { KeyUnescape(Key{'a', esc}) })

	// Generate valid streams of literal, separator and escaped bytes.
	r := rand.New(rand.NewSource(19))
	for range 4096 {
		var k Key
		for n := r.Intn(64); n > 0; n-- {
			switch r.Intn(4) {
			case 0:
				k = append(k, sep)
			case 1:
				k = append(k, esc, byte(r.Intn(256)))
			default:
				k = append(k, byte(r.Intn(32)))
			}
		}
		if !reflect.DeepEqual(referenceUnescape(k), KeyUnescape(k)) {
			t.Fatalf("changed decoding for %x", k)
		}
	}
}

// TestKeyUnescapeOwnership protects against iterator buffer reuse and cross-segment appends.
func TestKeyUnescapeOwnership(t *testing.T) {
	// Simulate moving the iterator to its next key.
	k := Key("one/two")
	got := KeyUnescape(k)
	clear(k)
	require.Equal(t, kv.Key{[]byte("one"), []byte("two")}, got)

	// Each returned slice must have its own append boundary.
	got[0] = append(got[0], '!')
	require.Equal(t, []byte("two"), got[1])
}
