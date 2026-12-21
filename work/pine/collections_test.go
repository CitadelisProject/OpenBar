package pine

import "testing"

const textArrayScript = `//@version=6
indicator("x")
var array<string> seen = array.new<string>()
seen.push(close > 2 ? "up" : "down")
string[] parts = str.split("b,a,c", ",")
parts.sort()
names = array.from("x", "y")
string joined = parts.join("-")
string first = seen.first()
n = 0
for s in names
    n += str.length(s)
plot(joined == "a-b-c" ? 1 : 0, "join")
plot(seen.indexof("up"), "indexof")
plot(first == "down" ? 1 : 0, "first")
plot(n, "loop")
plot(seen.size(), "size")
`

// Arrays hold text: made, split, pushed, sorted, joined, searched and
// looped over, as Pine's array<string>.
func TestTextArrays(t *testing.T) {
	_, m := run(t, textArrayScript, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, 1, 1, 1, 1)
	checkPlot(t, m, 1, -1, -1, 2, 2)
	checkPlot(t, m, 2, 1, 1, 1, 1)
	checkPlot(t, m, 3, 2, 2, 2, 2)
	checkPlot(t, m, 4, 1, 2, 3, 4)
}

func TestTextArraysRunAgain(t *testing.T) {
	checkIncremental(t, "text arrays", textArrayScript)
}
