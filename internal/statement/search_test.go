package statement

import "testing"

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		`\label{a}Let $\lambda \in \mathbb{R}$.`:                   `Let lambda in R .`,
		`$k$-means and $O(n\log n)$`:                               `k-means and O(n log n)`,
		`$\operatorname{OPT}_{\mathrm{crit}}$`:                     `OPT crit`,
		`\begin{enumerate}[(a)]\item[(i)] x\end{enumerate}`:        `x`,
		`Poincar\'e, Poincar\'{e}, Erd{\"o}s, Erd\H{o}s, Poincaré`: `Poincare, Poincare, Erdos, Erdos, Poincare`,
		`\frac{a}{b} \textbf{bold} \cite[p.~2]{Key}\\next`:         `frac a b bold next`,
		`\caption{Greedy}\State $x$ \If{$y$} \Return{z}\EndIf`:     `Greedy x y z`,
		"two\nlines~here }":                                        `two lines here`,
		`plain question, 50% off?`:                                 `plain question, 50`,
	} {
		if got := PlainText(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
