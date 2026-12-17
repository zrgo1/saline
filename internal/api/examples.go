package api

// These are shown on the site as they are in the index. All are quoted from
// papers under CC BY 4.0.

var examples = []example{
	{"peeling for the densest directed subgraph", "algorithm"},
	{"temporal spanner with few edges", ""},
	{"when does benign overfitting fail", ""},
}

// sample is a result of the first example.
var sample = Statement{
	Name: "Algorithm", Title: `Greedy peeling algorithm for $0.5$-approximate DDS`,
	Paper: Paper{Title: `Sparsification Framework for Directed Densest Subgraph`, Authors: []string{"Slobodan Mitrović", "Theodore Pan"}, License: "http://creativecommons.org/licenses/by/4.0/", URL: "https://arxiv.org/abs/2610.00846v1", Submitted: "2026-10"},
	Text: `\caption{Greedy peeling algorithm for $0.5$-approximate DDS}
\label{alg:greedy}
\textbf{Input:} bipartite graph $G = (S, T, E)$, parameters $D$ and $z$
\begin{algorithmic}[1]
\While{$S\neq \emptyset$ and $T\neq \emptyset$}
    \If{$|S|/|T| \geq z^2$}
        \State $i_\text{min}\gets$ vertex $i\in S$ that minimizes $|E(\{i\}, T)|$
        \If{$|E(\{i_\text{min}\}, T)| \geq D/(2z)$}
            \Return $(S, T)$
        \EndIf
        \State Remove $i_\text{min}$ from $S$
    \Else
        \State $j_\text{min}\gets$ vertex $j\in T$ that minimizes $|E(S, \{j\})|$
        \If{$|E(S, \{j_\text{min}\})| \geq Dz/2$}
            \Return $(S, T)$
        \EndIf
        \State Remove $j_\text{min}$ from $T$
    \EndIf
\EndWhile
\State \Return $(\emptyset, \emptyset)$
\end{algorithmic}`,
}

// push is an algorithm after its macros were expanded, and pushSource is the
// same one as its authors wrote it.
var push = Statement{
	Name: "Algorithm", Title: `$\textup{\texttt{BackwardPush}}(v)$~\cite{andersen2008local}`,
	Paper: Paper{Title: `Instance-Optimality of Single-Pair Personalized PageRank`, Authors: []string{"Christian Bertram", "Mads Vestergaard Jensen", "Mikkel Thorup", "Hanzhi Wang", "Shuyi Yan"}, License: "http://creativecommons.org/licenses/by/4.0/", URL: "https://arxiv.org/abs/2611.12198v1", Submitted: "2026-11"},
	Text: `\DontPrintSemicolon
\caption{$\textup{\texttt{BackwardPush}}(v)$~\cite{andersen2008local}}
\label{alg:backwardpush}
\KwIn{vertex $v$}
\KwOut{updated $r_b()$ and $p_b()$}
$r\gets r_b(v)$\; 
$r_b(v)\gets 0$\; 
$p_b(v)\gets p_b(v)+\alpha r$\; 
\For{\textup{each} $u \in \mathcal{N}_{\mathrm{in}}(v)$}{
    $r_b(u)\gets r_b(u)+(1-\alpha)r/d_\mathrm{out}(u)$\; 
}
\Return $r_b()$ and $p_b()$ \;`,
}

const pushSource = `\DontPrintSemicolon
\caption{$\pushback(v)$~\cite{andersen2008local}}
\label{alg:backwardpush}
\KwIn{vertex $v$}
\KwOut{updated $\rb()$ and $\pb()$}
$r\gets \rb(v)$\; 
$\rb(v)\gets 0$\; 
$\pb(v)\gets \pb(v)+\alpha r$\; 
\For{\textup{each} $u \in \Nin(v)$}{
    $\rb(u)\gets \rb(u)+(1-\alpha)r/\dout(u)$\; 
}
\Return $\rb()$ and $\pb()$ \;`
