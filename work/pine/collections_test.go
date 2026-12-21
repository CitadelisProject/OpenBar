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

const mapScript = `//@version=6
indicator("x")
var map<string, float> last = map.new<string, float>()
var counts = map.new<int, int>()
dir = close > close[1] ? "up" : "down"
prev = last.put(dir, close)
counts.put(dayofweek, nz(counts.get(dayofweek)) + 1)
copied = last.copy()
copied.remove("down")
total = 0.0
string ks = ""
for [k, v] in last
    total += v
    ks += k
plot(last.get("up"), "up")
plot(nz(prev, -1), "prev")
plot(last.size(), "size")
plot(copied.contains("down") ? 1 : 0, "copy")
plot(total, "loop")
plot(str.length(ks), "keys")
plot(array.sum(counts.values()), "counts")
`

// Maps keep pairs by key from bar to bar in the order put, and their
// functions and loops see them; a copy is a map of its own.
func TestMaps(t *testing.T) {
	_, m := run(t, mapScript, closes(5, 6, 4, 7))
	checkPlot(t, m, 0, nan, 6, 6, 7)
	checkPlot(t, m, 1, -1, -1, 5, 6)
	checkPlot(t, m, 2, 1, 2, 2, 2)
	checkPlot(t, m, 3, 0, 0, 0, 0)
	checkPlot(t, m, 4, 5, 11, 10, 11)
	checkPlot(t, m, 5, 4, 6, 6, 6)
	checkPlot(t, m, 6, 1, 2, 3, 4)
}

func TestMapsRunAgain(t *testing.T) {
	checkIncremental(t, "maps", mapScript)
}
