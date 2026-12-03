package pdf

import (
	"math"
	"strconv"
)

// content builds a PDF content stream. Numbers are written with at most four
// decimals, which is below a device pixel at any resolution the writer
// produces and keeps the bytes the same on every platform.
type content struct {
	b []byte
}

func (c *content) num(v float64) {
	if !(v == v) || math.IsInf(v, 0) {
		v = 0
	}
	c.b = appendNum(c.b, v)
	c.b = append(c.b, ' ')
}

// appendNum appends v with up to four decimals and no trailing zeros.
func appendNum(b []byte, v float64) []byte {
	r := math.Round(float64(v * 1e4))
	if r == 0 {
		return append(b, '0')
	}
	neg := r < 0
	if neg {
		r = -r
	}
	if r >= 1e15 {
		r = 1e15
	}
	n := uint64(r)
	if neg {
		b = append(b, '-')
	}
	ip, fp := n/10000, n%10000
	b = strconv.AppendUint(b, ip, 10)
	if fp != 0 {
		var d [4]byte
		for i := 3; i >= 0; i-- {
			d[i] = byte('0' + fp%10)
			fp /= 10
		}
		l := 4
		for d[l-1] == '0' {
			l--
		}
		b = append(b, '.')
		b = append(b, d[:l]...)
	}
	return b
}

// op writes the operands and then the operator, and a newline.
func (c *content) op(name string, v ...float64) {
	for _, x := range v {
		c.num(x)
	}
	c.b = append(c.b, name...)
	c.b = append(c.b, '\n')
}

// raw writes a fragment as it is.
func (c *content) raw(s string) { c.b = append(c.b, s...) }

// name writes a name operand.
func (c *content) name(n string) {
	c.b = append(c.b, '/')
	c.b = append(c.b, n...)
	c.b = append(c.b, ' ')
}

// hexString writes <...> of the bytes.
func (c *content) hexString(p []byte) {
	const h = "0123456789ABCDEF"
	c.b = append(c.b, '<')
	for _, x := range p {
		c.b = append(c.b, h[x>>4], h[x&15])
	}
	c.b = append(c.b, '>')
}

// matrix is a PDF matrix [a b c d e f] in the order of the cm operator: a
// point is a row vector multiplied from the left, x' = a x + c y + e.
type matrix [6]float64

var identity = matrix{1, 0, 0, 1, 0, 0}

// mul returns the matrix that applies m first and then n.
func (m matrix) mul(n matrix) matrix {
	return matrix{
		float64(m[0]*n[0]) + float64(m[1]*n[2]),
		float64(m[0]*n[1]) + float64(m[1]*n[3]),
		float64(m[2]*n[0]) + float64(m[3]*n[2]),
		float64(m[2]*n[1]) + float64(m[3]*n[3]),
		float64(m[4]*n[0]) + float64(m[5]*n[2]) + n[4],
		float64(m[4]*n[1]) + float64(m[5]*n[3]) + n[5],
	}
}

func (m matrix) apply(x, y float64) (float64, float64) {
	return float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]
}

func (m matrix) invert() (matrix, bool) {
	det := float64(m[0]*m[3]) - float64(m[1]*m[2])
	if !(math.Abs(det) > 1e-12) {
		return identity, false
	}
	a, b, c, d := m[3]/det, -m[1]/det, -m[2]/det, m[0]/det
	return matrix{a, b, c, d, -(float64(m[4]*a) + float64(m[5]*c)), -(float64(m[4]*b) + float64(m[5]*d))}, true
}

// fromCSS converts an onerender matrix (the order of CSS matrix()) to a PDF
// one; the two use the same six numbers.
func fromCSS(m [6]float64) matrix { return matrix(m) }
