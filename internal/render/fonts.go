package render

// FontFamily is the pages' font stack, as the stylesheets' body and
// .alert-text set it, for text drawn outside them: charts and SVG
// pictures. Antonio, which every page loads, then a condensed face of each
// platform consoles run on, then the generic sans serif, which the
// stylesheets' font-stretch: condensed asks for its condensed face
// (lcars-spec T2). Family names are in single quotes, so it can go in a
// double-quoted attribute.
const FontFamily = "Antonio, 'Arial Narrow', 'Avenir Next Condensed', 'Roboto Condensed', sans-serif-condensed, " +
	"'Bahnschrift Condensed', 'Liberation Sans Narrow', 'Nimbus Sans Narrow', 'Piboto Condensed', " +
	"'Ubuntu Condensed', 'DejaVu Sans Condensed', sans-serif"

// ChartFont is the charts' font: the stylesheets' --font-stack. A chart
// is drawn into the page, so its text takes the stack from there, and its
// SVG names the stack once rather than on every label.
const ChartFont = "var(--font-stack)"
