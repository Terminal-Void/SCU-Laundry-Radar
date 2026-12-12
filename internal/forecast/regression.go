package forecast

import (
	"math"

	"gonum.org/v1/gonum/mat"
)

// Fit the change in idle share relative to persistence. Shrinking the
// coefficients towards zero therefore favours the observed state, not zero idle.
type features [11]float64

type regression struct {
	gram     *mat.SymDense
	rhs      *mat.VecDense
	input    *mat.VecDense
	halfLife int64 // minutes, zero gives every pair equal weight
	last     int64
}

func newRegression(halfLife int64) *regression {
	n := len(features{})
	return &regression{gram: mat.NewSymDense(n, nil), rhs: mat.NewVecDense(n, nil), input: mat.NewVecDense(n, nil), halfLife: halfLife}
}

// Update X'X and X'y as labels mature. Both variants use the same solver;
// exponential forgetting scales the accumulated observations, not the penalty.
func (r *regression) observe(minute int64, x features, delta float64) {
	if r.halfLife > 0 && r.last != 0 {
		weight := math.Exp2(-float64(minute-r.last) / float64(r.halfLife))
		r.gram.ScaleSym(weight, r.gram)
		r.rhs.ScaleVec(weight, r.rhs)
	}
	r.last = minute
	copy(r.input.RawVector().Data, x[:])
	r.gram.SymRankOne(r.gram, 1, r.input)
	r.rhs.AddScaledVec(r.rhs, delta, r.input)
}

type coefficients features

func (r *regression) fit() (coefficients, bool) {
	normal := mat.NewSymDense(r.gram.SymmetricDim(), nil)
	normal.CopySym(r.gram)
	for i := range normal.SymmetricDim() {
		normal.SetSym(i, i, normal.At(i, i)+1)
	}
	var chol mat.Cholesky
	var beta mat.VecDense
	if !chol.Factorize(normal) || chol.SolveVecTo(&beta, r.rhs) != nil {
		return coefficients{}, false
	}
	return coefficients(beta.RawVector().Data), true
}

func (beta coefficients) predict(x features, idle, total int) float64 {
	var change float64
	for i, weight := range beta {
		change += x[i] * weight
	}
	return min(float64(total), max(0, float64(idle)+change*float64(total)))
}
