package svg

import (
	"encoding/base64"
	"strings"
)

// Limits on inline SVG data-URI <image> elements.
const (
	maxImageDepth = 8
	maxImageBytes = 1 << 20
)

// image compiles an inline SVG data-URI <image> element into the element's
// viewport. External, raster, or malformed images are left out and reported
// as unsupported.
func (c *compiler) image(e *elem, st *style) []*node {
	if !st.visible {
		return nil
	}
	href := e.attrs["href"]
	if !isSVGDataURI(href) {
		return nil
	}
	if c.imageDepth >= maxImageDepth {
		c.rep.add("<image>")
		return nil
	}
	data, ok := decodeSVGDataURI(href)
	if !ok {
		c.rep.add("<image>")
		return nil
	}
	subRoot, err := parseXML(data)
	if err != nil {
		c.rep.add("<image>")
		return nil
	}
	sh := parseSheets(subRoot, c.rep)
	if sh.scheme {
		c.scheme = true
	}
	cascade(subRoot, sh, c.dark, c.rep)
	sub := newCompiler(subRoot, c.rep, c.ext)
	sub.budget = c.budget
	sub.imageDepth = c.imageDepth + 1
	sub.dark = c.dark
	// An embedded <image> SVG is a standalone document whose initial
	// color is black, isolated from the host document's currentColor.
	sub.base.color, sub.base.colorSet = black, true
	subDoc := sub.doc()
	c.budget = sub.budget
	c.scheme = c.scheme || sub.scheme
	reportElems(subRoot, c.rep, true)
	if subDoc.root == nil {
		return nil
	}

	x, y := c.length(e, "x", c.vw, 0), c.length(e, "y", c.vh, 0)
	w, wok := parseLength(e.attrs["width"], c.vw)
	h, hok := parseLength(e.attrs["height"], c.vh)
	switch {
	case wok && hok:
	case wok:
		if subDoc.w > 0 && subDoc.h > 0 {
			h = w * subDoc.h / subDoc.w
		} else {
			h = subDoc.h
		}
	case hok:
		if subDoc.w > 0 && subDoc.h > 0 {
			w = h * subDoc.w / subDoc.h
		} else {
			w = subDoc.w
		}
	default:
		w, h = subDoc.w, subDoc.h
	}
	if w <= 0 || h <= 0 {
		return nil
	}

	parAttr := e.attrs["preserveAspectRatio"]
	par := parseAspect(parAttr)
	if f := strings.Fields(parAttr); len(f) > 0 && f[0] == "defer" && subRoot.attrs["preserveAspectRatio"] != "" {
		par = subDoc.par
	}

	inner := &node{m: viewBoxTransform(subDoc.view, par, w, h), kids: []*node{subDoc.root}}
	c.finish(inner, &c.base)
	var r path
	r.rect(0, 0, w, h, 0, 0)
	clipped := &node{m: translate(x, y), kids: []*node{inner}}
	cs := c.base
	c.finish(clipped, &cs)
	clipped.clip = &clipDef{m: identity, kids: []*node{{m: identity, shape: &shape{path: r}}}}
	clipped.flat = true
	return []*node{clipped}
}

// decodeSVGDataURI decodes a self-contained data:image/svg+xml URI (base64
// or percent-/UTF-8-encoded).
func decodeSVGDataURI(href string) ([]byte, bool) {
	s := strings.TrimSpace(href)
	if len(s) < 5 || !strings.EqualFold(s[:5], "data:") {
		return nil, false
	}
	meta, payload, ok := strings.Cut(s[5:], ",")
	if !ok {
		return nil, false
	}
	parts := strings.Split(meta, ";")
	if !strings.EqualFold(strings.TrimSpace(parts[0]), "image/svg+xml") {
		return nil, false
	}
	isBase64 := false
	for _, p := range parts[1:] {
		if strings.EqualFold(strings.TrimSpace(p), "base64") {
			isBase64 = true
		}
	}
	if isBase64 {
		if len(payload) > maxImageBytes*4 {
			return nil, false
		}
		if strings.ContainsRune(payload, '%') {
			payload = string(percentDecode(payload))
		}
		var b strings.Builder
		b.Grow(len(payload))
		for i := range len(payload) {
			if !isSpace(payload[i]) {
				b.WriteByte(payload[i])
			}
		}
		clean := b.String()
		if len(clean) > maxImageBytes*4/3+4 {
			return nil, false
		}
		enc := base64.StdEncoding
		if !strings.HasSuffix(clean, "=") {
			enc = base64.RawStdEncoding
		}
		data, err := enc.DecodeString(clean)
		if err != nil || len(data) > maxImageBytes {
			return nil, false
		}
		return data, true
	}
	if len(payload) > maxImageBytes {
		return nil, false
	}
	return percentDecode(payload), true
}

// percentDecode decodes %XX escapes without altering '+' or bare '%' bytes
// (such as width="100%" in unencoded data:image/svg+xml;utf8,... URIs).
func percentDecode(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := hexNibble(s[i+1])
			lo, ok2 := hexNibble(s[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return out
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
