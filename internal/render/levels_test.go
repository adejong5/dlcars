package render

import (
	"fmt"
	"math"
	"testing"
)

// Every theme's three level colors read as low, medium and high at a glance
// (lcars-spec C6), measured in CIELAB:
//
//   - Neighbors are told apart: low and medium, and medium and high, are at
//     least 20 apart in CIEDE2000. About 2 is the least a viewer notices
//     side by side; 20 is a plain difference between small segments seen
//     at a distance. Two oranges a step apart (8.5) or two light blues
//     (19.6) fall short of it.
//   - They are in an order. Either from dark to light: lightness (L*)
//     rises at least 10 at each step. Or from cool to hot: each color has a
//     hue (chroma 15 or more) on the arc from blue through cyan, green,
//     yellow and orange to red (LCh hue 300° down to 20°, not through the
//     purples), and moves at least 10° hotter at each step.
//   - The low color stands out from an empty segment (white at 6% on
//     black) by 20 or more.
func TestLevelColorsReadInOrder(t *testing.T) {
	const distinct, step, lightStep, minChroma = 20.0, 10.0, 10.0, 15.0
	empty, _ := cielab("#0f0f0f")
	for _, theme := range Themes() {
		v := ThemeVars(theme)
		var lab [3][3]float64
		names := [3]string{"--level-low", "--level-mid", "--level-high"}
		ok := true
		for i, n := range names {
			var good bool
			if lab[i], good = cielab(v[n]); !good {
				t.Errorf("%s: %s %q isn't a #rrggbb color", theme, n, v[n])
				ok = false
			}
		}
		if !ok {
			continue
		}
		desc := fmt.Sprintf("%s (%s, %s, %s)", theme, v[names[0]], v[names[1]], v[names[2]])
		for i := 0; i < 2; i++ {
			if d := ciede2000(lab[i], lab[i+1]); d < distinct {
				t.Errorf("%s: %s and %s are %.1f apart, want %.0f", desc, names[i], names[i+1], d, distinct)
			}
		}
		if d := ciede2000(lab[0], empty); d < distinct {
			t.Errorf("%s: --level-low is %.1f from an empty segment, want %.0f", desc, d, distinct)
		}
		darkToLight, coolToHot := true, true
		var heat [3]float64
		for i, c := range lab {
			chroma := math.Hypot(c[1], c[2])
			hue := math.Mod(math.Atan2(c[2], c[1])*180/math.Pi+360, 360)
			heat[i] = math.Mod(300-hue+360, 360) // 0 blue … 280 red
			if chroma < minChroma || heat[i] > 280 {
				coolToHot = false
			}
		}
		for i := 0; i < 2; i++ {
			if lab[i+1][0]-lab[i][0] < lightStep {
				darkToLight = false
			}
			if heat[i+1]-heat[i] < step {
				coolToHot = false
			}
		}
		if !darkToLight && !coolToHot {
			t.Errorf("%s: neither dark to light (L* %.0f, %.0f, %.0f) nor cool to hot (%.0f°, %.0f°, %.0f° from blue)",
				desc, lab[0][0], lab[1][0], lab[2][0], heat[0], heat[1], heat[2])
		}
	}
}

// cielab is a #rrggbb color in CIELAB (D65).
func cielab(c string) ([3]float64, bool) {
	var r, g, b int
	if n, _ := fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b); n != 3 || len(c) != 7 {
		return [3]float64{}, false
	}
	lin := func(v int) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	R, G, B := lin(r), lin(g), lin(b)
	x := (0.4124564*R + 0.3575761*G + 0.1804375*B) / 0.95047
	y := 0.2126729*R + 0.7151522*G + 0.0721750*B
	z := (0.0193339*R + 0.1191920*G + 0.9503041*B) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}, true
}

// ciede2000 is the CIEDE2000 color difference of two CIELAB colors.
func ciede2000(c1, c2 [3]float64) float64 {
	rad, deg := math.Pi/180, 180/math.Pi
	L1, a1, b1 := c1[0], c1[1], c1[2]
	L2, a2, b2 := c2[0], c2[1], c2[2]
	cb := (math.Hypot(a1, b1) + math.Hypot(a2, b2)) / 2
	g := 0.5 * (1 - math.Sqrt(math.Pow(cb, 7)/(math.Pow(cb, 7)+math.Pow(25, 7))))
	a1p, a2p := (1+g)*a1, (1+g)*a2
	C1p, C2p := math.Hypot(a1p, b1), math.Hypot(a2p, b2)
	hue := func(b, a float64) float64 { return math.Mod(math.Atan2(b, a)*deg+360, 360) }
	h1p, h2p := hue(b1, a1p), hue(b2, a2p)
	dLp, dCp := L2-L1, C2p-C1p
	dhp := 0.0
	if C1p*C2p != 0 {
		dhp = h2p - h1p
		if dhp > 180 {
			dhp -= 360
		} else if dhp < -180 {
			dhp += 360
		}
	}
	dHp := 2 * math.Sqrt(C1p*C2p) * math.Sin(dhp/2*rad)
	Lbp, Cbp := (L1+L2)/2, (C1p+C2p)/2
	hbp := h1p + h2p
	if C1p*C2p != 0 {
		switch {
		case math.Abs(h1p-h2p) <= 180:
			hbp = (h1p + h2p) / 2
		case h1p+h2p < 360:
			hbp = (h1p + h2p + 360) / 2
		default:
			hbp = (h1p + h2p - 360) / 2
		}
	}
	T := 1 - 0.17*math.Cos((hbp-30)*rad) + 0.24*math.Cos(2*hbp*rad) + 0.32*math.Cos((3*hbp+6)*rad) - 0.20*math.Cos((4*hbp-63)*rad)
	sq := func(x float64) float64 { return x * x }
	dTheta := 30 * math.Exp(-sq((hbp-275)/25))
	Rc := 2 * math.Sqrt(math.Pow(Cbp, 7)/(math.Pow(Cbp, 7)+math.Pow(25, 7)))
	Sl := 1 + 0.015*sq(Lbp-50)/math.Sqrt(20+sq(Lbp-50))
	Sc := 1 + 0.045*Cbp
	Sh := 1 + 0.015*Cbp*T
	Rt := -math.Sin(2*dTheta*rad) * Rc
	return math.Sqrt(sq(dLp/Sl) + sq(dCp/Sc) + sq(dHp/Sh) + Rt*(dCp/Sc)*(dHp/Sh))
}

// CIEDE2000 against the published test data (Sharma, Wu and Dalal, 2005).
func TestCIEDE2000(t *testing.T) {
	for _, c := range []struct {
		a, b [3]float64
		want float64
	}{
		{[3]float64{50, 2.6772, -79.7751}, [3]float64{50, 0, -82.7485}, 2.0425},
		{[3]float64{50, 2.5, 0}, [3]float64{73, 25, -18}, 27.1492},
		{[3]float64{60.2574, -34.0099, 36.2677}, [3]float64{60.4626, -34.1751, 39.4387}, 1.2644},
		{[3]float64{22.7233, 20.0904, -46.6940}, [3]float64{23.0331, 14.9730, -42.5619}, 2.0373},
	} {
		if got := ciede2000(c.a, c.b); math.Abs(got-c.want) > 1e-4 {
			t.Errorf("ciede2000(%v, %v) = %.4f, want %.4f", c.a, c.b, got, c.want)
		}
	}
}
