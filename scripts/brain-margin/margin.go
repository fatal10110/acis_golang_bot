package main

import (
	"math"
	"math/rand/v2"
	"slices"
)

// figure is one of the three per-bot-hour figures a run is judged by.
type figure int

const (
	deaths figure = iota
	exp
	adena
	figures
)

var figureNames = [figures]string{"deaths", "exp", "adena"}

func (u unit) value(f figure) float64 {
	switch f {
	case deaths:
		return u.Deaths
	case exp:
		return u.Exp
	default:
		return u.Adena
	}
}

// point is the margin at one sample size: the P90 of the absolute
// difference between the halves, in percent of the whole run's rate.
type point struct {
	Units int
	Hours float64 // mean bot-hours of both halves together
	P90   [figures]float64
}

// defaultFractions are the shares of the run's units a sample takes, from
// a few bots to all of them.
var defaultFractions = []float64{
	0.02, 0.03, 0.04, 0.05, 0.06, 0.08, 0.10, 0.125, 0.15, 0.20,
	0.25, 0.30, 0.40, 0.50, 0.60, 0.70, 0.80, 0.90, 1.0,
}

// rates returns the whole run's figure per bot-hour.
func rates(units []unit) (base [figures]float64) {
	var hours float64
	var sum [figures]float64
	for _, u := range units {
		hours += u.Hours
		for f := range figures {
			sum[f] += u.value(f)
		}
	}
	if hours > 0 {
		for f := range figures {
			base[f] = sum[f] / hours
		}
	}
	return base
}

// sweep takes, for each fraction, reps random samples of that share of the
// units (without replacement), splits each sample into two halves at random
// (the first half takes floor(k/2) units, the second the rest), and reads
// the P90 of |rate(A) - rate(B)| / rate(whole run) * 100 for each figure. A
// half's rate is the sum of its figure over the sum of its bot-hours.
func sweep(units []unit, fractions []float64, reps int, rng *rand.Rand) []point {
	base := rates(units)
	idx := make([]int, len(units))
	for i := range idx {
		idx[i] = i
	}
	var points []point
	last := 0
	for _, frac := range fractions {
		k := max(2, int(math.Round(frac*float64(len(units)))))
		k = min(k, len(units))
		if k == last {
			continue
		}
		last = k
		diffs := [figures][]float64{}
		var hours float64
		for range reps {
			rng.Shuffle(len(idx), func(i, j int) { idx[i], idx[j] = idx[j], idx[i] })
			var ha, hb float64
			var sa, sb [figures]float64
			for n, i := range idx[:k] {
				u := units[i]
				if n < k/2 {
					ha += u.Hours
					for f := range figures {
						sa[f] += u.value(f)
					}
				} else {
					hb += u.Hours
					for f := range figures {
						sb[f] += u.value(f)
					}
				}
			}
			hours += ha + hb
			for f := range figures {
				d := math.NaN()
				if ha > 0 && hb > 0 && base[f] != 0 {
					d = math.Abs(sa[f]/ha-sb[f]/hb) / math.Abs(base[f]) * 100
				}
				diffs[f] = append(diffs[f], d)
			}
		}
		p := point{Units: k, Hours: hours / float64(reps)}
		for f := range figures {
			p.P90[f] = percentile(diffs[f], 0.9)
		}
		points = append(points, p)
	}
	return points
}

// percentile is the nearest-rank quantile. A NaN among the values makes
// the result NaN: a split with an empty half has no difference.
func percentile(values []float64, q float64) float64 {
	if len(values) == 0 || slices.ContainsFunc(values, math.IsNaN) {
		return math.NaN()
	}
	s := slices.Clone(values)
	slices.Sort(s)
	rank := int(math.Ceil(q*float64(len(s)))) - 1
	return s[max(rank, 0)]
}

// leastHours is the least size at which a figure's P90 is under effect
// (percent). measured is the mean bot-hours of the smallest sample from
// which the P90 is under the effect at every larger sample too; it is NaN
// when the run's own size does not reach it. fit extends the 1/sqrt(hours)
// law, P90 = c / sqrt(hours), with c averaged in the logarithm over all
// points: it is an extrapolation where it exceeds the run.
func leastHours(points []point, f figure, effect float64) (measured, fit float64) {
	measured = math.NaN()
	for i := len(points) - 1; i >= 0 && points[i].P90[f] < effect; i-- {
		measured = points[i].Hours
	}
	var sum float64
	var n int
	for _, p := range points {
		if p.P90[f] > 0 && !math.IsNaN(p.P90[f]) {
			sum += math.Log(p.P90[f]) + 0.5*math.Log(p.Hours)
			n++
		}
	}
	fit = math.NaN()
	if n > 0 && effect > 0 {
		c := math.Exp(sum / float64(n))
		fit = (c / effect) * (c / effect)
	}
	return measured, fit
}
