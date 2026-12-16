// Command defaultrisk trains a plain logistic regression on the numbers in the Lending Club extract
// and reports how well it ranks loans by default. It runs for real, on this machine. It is here to
// show the other kind of tool: a trained model on labelled outcomes, which a decision model is not.
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"

	"example.com/decisions/lc"
)

const nFeat = 8

func features(l lc.Loan) [nFeat]float64 {
	own := 0.0
	if l.Home == "OWN" {
		own = 1
	}
	rent := 0.0
	if l.Home == "RENT" {
		rent = 1
	}
	return [nFeat]float64{
		l.FICO, l.DTI, math.Log1p(l.Revenue), math.Log1p(l.Amount),
		l.Amount / math.Max(l.Revenue, 1), l.EmpYrs, own, rent,
	}
}

func main() {
	csvPath := flag.String("csv", "", "path to LC_loans_granting_model_dataset.csv")
	seed := flag.Int64("seed", 1, "split seed")
	flag.Parse()
	if *csvPath == "" {
		fmt.Fprintln(os.Stderr, "need -csv")
		os.Exit(2)
	}
	f, err := os.Open(*csvPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()
	rng := rand.New(rand.NewSource(*seed))
	var trX, teX [][nFeat]float64
	var trY, teY []float64
	err = lc.Read(f, func(l lc.Loan) error {
		y := 0.0
		if l.Default {
			y = 1
		}
		if rng.Float64() < 0.8 {
			trX, trY = append(trX, features(l)), append(trY, y)
		} else {
			teX, teY = append(teX, features(l)), append(teY, y)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	mean, sd := stats(trX)
	norm := func(xs [][nFeat]float64) {
		for i := range xs {
			for j := range xs[i] {
				xs[i][j] = (xs[i][j] - mean[j]) / sd[j]
			}
		}
	}
	norm(trX)
	norm(teX)
	w, b := train(trX, trY)
	scores := make([]float64, len(teX))
	for i, x := range teX {
		scores[i] = predict(w, b, x)
	}
	fmt.Printf("rows: train=%d test=%d  default rate: train=%.4f test=%.4f\n", len(trX), len(teX), rate(trY), rate(teY))
	fmt.Printf("test AUC: %.4f\n", auc(scores, teY))
	deciles(scores, teY)
}

func stats(xs [][nFeat]float64) (mean, sd [nFeat]float64) {
	n := float64(len(xs))
	for _, x := range xs {
		for j, v := range x {
			mean[j] += v / n
		}
	}
	for _, x := range xs {
		for j, v := range x {
			sd[j] += (v - mean[j]) * (v - mean[j]) / n
		}
	}
	for j := range sd {
		sd[j] = math.Max(math.Sqrt(sd[j]), 1e-9)
	}
	return
}

func sigmoid(z float64) float64 { return 1 / (1 + math.Exp(-z)) }

func predict(w [nFeat]float64, b float64, x [nFeat]float64) float64 {
	z := b
	for j := range x {
		z += w[j] * x[j]
	}
	return sigmoid(z)
}

// train is full-batch gradient descent: slow in theory, a few seconds here.
func train(xs [][nFeat]float64, ys []float64) ([nFeat]float64, float64) {
	var w [nFeat]float64
	var b float64
	n := float64(len(xs))
	for it := 0; it < 300; it++ {
		var gw [nFeat]float64
		var gb float64
		for i, x := range xs {
			e := predict(w, b, x) - ys[i]
			for j := range x {
				gw[j] += e * x[j]
			}
			gb += e
		}
		for j := range w {
			w[j] -= 0.5 * gw[j] / n
		}
		b -= 0.5 * gb / n
	}
	return w, b
}

func rate(ys []float64) float64 {
	s := 0.0
	for _, y := range ys {
		s += y
	}
	return s / float64(len(ys))
}

// auc is the chance a random defaulted loan is scored riskier than a random repaid one.
func auc(scores, ys []float64) float64 {
	idx := make([]int, len(scores))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return scores[idx[a]] < scores[idx[b]] })
	var rankSum, pos float64
	for r, i := range idx {
		if ys[i] == 1 {
			rankSum += float64(r + 1)
			pos++
		}
	}
	neg := float64(len(ys)) - pos
	return (rankSum - pos*(pos+1)/2) / (pos * neg)
}

// deciles shows the default rate in the safest tenth and the riskiest tenth of the test set.
func deciles(scores, ys []float64) {
	idx := make([]int, len(scores))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return scores[idx[a]] < scores[idx[b]] })
	d := len(idx) / 10
	part := func(from, to int) float64 {
		s := 0.0
		for _, i := range idx[from:to] {
			s += ys[i]
		}
		return s / float64(to-from)
	}
	fmt.Printf("default rate in the lowest-scored tenth: %.4f\n", part(0, d))
	fmt.Printf("default rate in the highest-scored tenth: %.4f\n", part(len(idx)-d, len(idx)))
}
