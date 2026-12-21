import game.Game;
import main.collections.FastArrayList;
import other.GameLoader;
import other.context.Context;
import other.move.Move;
import other.state.container.ContainerState;
import other.trial.Trial;

import java.io.File;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;

/**
 * Plays random Shogello games in Ludii and prints one JSON object per game.
 *
 * Usage: java -cp Ludii-1.3.14.jar:tools/ludii Harness &lt;lud-path&gt; &lt;seed&gt; &lt;games&gt;
 *
 * Squares are Go squares (y*9+x, y=0 at the top); a stone drop has from = -1.
 * Ludii's two-stage turn (move, then Promote/Pass) is collapsed into one move.
 * See tools/ludii/README.md for the board string.
 */
public class Harness {
    static final int N = 9;

    /** One normalized move: the Ludii first-stage move and, if any, the second-stage choice. */
    static class Norm {
        Move first;
        Move second; // Ludii move applied after first (Promote or Pass), or null
        int from, to;
        boolean promote;
    }

    static int goSquare(int site) {
        return (N - 1 - site / N) * N + site % N;
    }

    static boolean isDrop(Move m, int numBoardSites) {
        return m.from() >= numBoardSites;
    }

    static boolean isPromoteMove(Move m) {
        return m.actions().stream().anyMatch(a -> a.getClass().getSimpleName().contains("Promote"));
    }

    static String kindName(String comp) {
        return comp.replaceAll("[0-9]+$", "");
    }

    static char kindChar(String kind) {
        switch (kind) {
            case "Osho": return 'K';
            case "Hisha": return 'R';
            case "Kakugyo": return 'B';
            case "Kinsho": return 'G';
            case "Ginsho": return 'S';
            case "Keima": return 'N';
            case "Kyosha": return 'L';
            case "Fuhyo": return 'P';
            case "Ryuo": return 'D';
            case "Ryuma": return 'H';
            case "Narigin": return 'A';
            case "Narikei": return 'E';
            case "Narikyo": return 'M';
            case "Tokin": return 'T';
            case "Stone": return 'X';
        }
        throw new IllegalStateException("unknown piece " + kind);
    }

    static String board(Context c) {
        ContainerState cs = c.state().containerStates()[0];
        StringBuilder sb = new StringBuilder();
        for (int y = 0; y < N; y++) {
            for (int x = 0; x < N; x++) {
                int site = (N - 1 - y) * N + x;
                int what = cs.whatCell(site);
                if (what == 0) {
                    sb.append('.');
                } else {
                    String name = c.components()[what].name();
                    char ch = kindChar(kindName(name));
                    int owner = cs.whoCell(site);
                    sb.append(owner == 1 ? ch : Character.toLowerCase(ch));
                }
            }
        }
        return sb.toString();
    }

    static int stonesInHand(Context c, int player) {
        // (hand Each) creates one hand container per player: container index == player number.
        int site = c.game().equipment().sitesFrom()[player];
        return c.state().containerStates()[player].countCell(site);
    }

    static List<Norm> normalize(Game g, Context c) {
        int numBoardSites = c.board().numSites();
        int mover = c.state().mover();
        List<Norm> out = new ArrayList<>();
        FastArrayList<Move> moves = g.moves(c).moves();
        for (Move m : moves) {
            Norm n = new Norm();
            n.first = m;
            n.from = isDrop(m, numBoardSites) ? -1 : goSquare(m.from());
            n.to = goSquare(m.to());

            Context probe = new Context(c);
            g.apply(probe, m);
            boolean secondStage = !probe.trial().over() && probe.state().mover() == mover;
            if (secondStage) {
                // Optional promotion: Promote or Pass.
                Move promote = null, pass = null;
                for (Move m2 : g.moves(probe).moves()) {
                    if (isPromoteMove(m2)) promote = m2; else pass = m2;
                }
                if (promote == null || pass == null) {
                    throw new IllegalStateException("unexpected second stage for " + m);
                }
                n.second = pass;
                n.promote = false;
                out.add(n);
                Norm p = new Norm();
                p.first = m;
                p.second = promote;
                p.from = n.from;
                p.to = n.to;
                p.promote = true;
                out.add(p);
            } else {
                // Forced promotion happens inside the first stage: detect by piece change.
                if (n.from >= 0) {
                    String before = kindName(c.components()[c.state().containerStates()[0].whatCell(m.from())].name());
                    String after = kindName(probe.components()[probe.state().containerStates()[0].whatCell(m.to())].name());
                    n.promote = !before.equals(after);
                }
                out.add(n);
            }
        }
        return out;
    }

    static String result(Context c) {
        if (!c.trial().over()) return "";
        double[] r = c.trial().ranking();
        if (r[1] == r[2]) return "draw";
        return r[1] < r[2] ? "black" : "white"; // rank 1 is the winner
    }

    static String moveJson(Norm n) {
        return "[" + n.from + "," + n.to + "," + n.promote + "]";
    }

    public static void main(String[] args) {
        Game g = GameLoader.loadGameFromFile(new File(args[0]));
        long seed = Long.parseLong(args[1]);
        int games = Integer.parseInt(args[2]);
        Random rng = new Random(seed);
        StringBuilder sb = new StringBuilder();

        for (int gi = 0; gi < games; gi++) {
            Trial t = new Trial(g);
            Context c = new Context(g, t);
            g.start(c);
            sb.setLength(0);
            sb.append("{\"plies\":[");
            boolean first = true;
            while (!t.over()) {
                List<Norm> legal = normalize(g, c);
                if (legal.isEmpty()) throw new IllegalStateException("no legal moves but game not over");
                Norm pick = legal.get(rng.nextInt(legal.size()));
                g.apply(c, pick.first);
                if (pick.second != null) g.apply(c, pick.second);

                if (!first) sb.append(',');
                first = false;
                sb.append("{\"legal\":[");
                for (int i = 0; i < legal.size(); i++) {
                    if (i > 0) sb.append(',');
                    sb.append(moveJson(legal.get(i)));
                }
                sb.append("],\"chosen\":").append(moveJson(pick));
                sb.append(",\"board\":\"").append(board(c)).append('|')
                  .append(stonesInHand(c, 1)).append(',').append(stonesInHand(c, 2)).append('"');
                sb.append(",\"result\":\"").append(result(c)).append("\"}");
            }
            sb.append("],\"result\":\"").append(result(c)).append("\"}");
            System.out.println(sb);
        }
    }
}
