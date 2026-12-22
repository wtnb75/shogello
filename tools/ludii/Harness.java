import game.Game;
import main.collections.FastArrayList;
import other.GameLoader;
import other.context.Context;
import other.move.Move;
import other.state.container.ContainerState;
import other.trial.Trial;

import java.io.File;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Random;

/**
 * Plays Shogello games in Ludii and prints one JSON object per game.
 *
 * Usage: java -cp Ludii-1.3.14.jar:tools/ludii Harness <lud-path> <seed> <games> [random|king|stone|trap]
 *        java -cp Ludii-1.3.14.jar:tools/ludii Harness <lud-path> replay <from,to,promote>...
 *
 * The first form plays random games, or games biased towards rare positions;
 * the second one game with the given moves.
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

    /** Chooses the next move of a game, or returns null to stop playing. */
    interface Picker {
        Norm pick(Context c, List<Norm> legal, int ply);
    }

    /** Plays one game with the moves of the picker and returns its JSON line. */
    static String play(Game g, Picker picker) {
        Trial t = new Trial(g);
        Context c = new Context(g, t);
        g.start(c);
        StringBuilder sb = new StringBuilder("{\"plies\":[");
        for (int ply = 0; !t.over(); ply++) {
            List<Norm> legal = normalize(g, c);
            if (legal.isEmpty()) throw new IllegalStateException("no legal moves but game not over");
            Norm pick = picker.pick(c, legal, ply);
            if (pick == null) break;
            g.apply(c, pick.first);
            if (pick.second != null) g.apply(c, pick.second);

            if (ply > 0) sb.append(',');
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
        return sb.toString();
    }

    /** Picks moves[ply], which must be legal; stops after the last one. */
    static Picker scripted(String[] moves, int[] played) {
        return (c, legal, ply) -> {
            if (ply >= moves.length) return null;
            for (Norm n : legal) {
                if ((n.from + "," + n.to + "," + n.promote).equals(moves[ply])) {
                    played[0]++;
                    return n;
                }
            }
            throw new IllegalStateException("illegal move " + moves[ply] + " at ply " + (ply + 1));
        };
    }

    static <T> T any(Random rng, List<T> list) {
        return list.get(rng.nextInt(list.size()));
    }

    static int distance(int a, int b) {
        return Math.max(Math.abs(a % N - b % N), Math.abs(a / N - b / N));
    }

    /** Half of the time, a move that ends closest to the enemy king. */
    static Picker nearKing(Random rng) {
        return (c, legal, ply) -> {
            if (rng.nextBoolean()) return any(rng, legal);
            int king = board(c).indexOf(c.state().mover() == 1 ? 'k' : 'K');
            int best = legal.stream().mapToInt(n -> distance(n.to, king)).min().getAsInt();
            return any(rng, legal.stream().filter(n -> distance(n.to, king) == best).toList());
        };
    }

    /** A stone drop three times out of four, when there is one. */
    static Picker stoneFirst(Random rng) {
        return (c, legal, ply) -> {
            List<Norm> drops = legal.stream().filter(n -> n.from < 0).toList();
            return !drops.isEmpty() && rng.nextInt(4) > 0 ? any(rng, drops) : any(rng, legal);
        };
    }

    /**
     * Scores the position after a move: the lower, the closer the victim is to having
     * no legal move. It prefers few victim pieces, few free squares around the victim
     * king and a victim king near the edge. A move that removes a king scores worst,
     * and one that ends the game with both kings scores best.
     */
    static int trapScore(Game g, Context c, Norm n, int victim) {
        Context probe = new Context(c);
        g.apply(probe, n.first);
        if (n.second != null) g.apply(probe, n.second);
        String b = board(probe);
        int king = b.indexOf(victim == 1 ? 'K' : 'k');
        if (king < 0 || b.indexOf(victim == 1 ? 'k' : 'K') < 0) return Integer.MAX_VALUE;
        // Over with both kings: the next player cannot move (or the move limit is
        // reached, where every such move scores the same and the choice is random).
        if (probe.trial().over()) return -1;

        int pieces = 0;
        for (int i = 0; i < N * N; i++) {
            char ch = b.charAt(i);
            if (ch != '.' && Character.toUpperCase(ch) != 'X' && Character.isUpperCase(ch) == (victim == 1)) {
                pieces++;
            }
        }
        int x = king % N, y = king / N, free = 0;
        for (int i = 0; i < N * N; i++) {
            if (distance(i, king) != 1) continue;
            char ch = b.charAt(i);
            if (ch == '.' || Character.isUpperCase(ch) != (victim == 1)) free++;
        }
        return 2 * pieces + free + 2 * (Math.min(x, N - 1 - x) + Math.min(y, N - 1 - y));
    }

    /**
     * Both players work towards a position where the victim cannot move, with a
     * random move 5% of the time.
     */
    static Picker trap(Game g, Random rng, int victim) {
        return (c, legal, ply) -> {
            if (rng.nextInt(20) == 0) return any(rng, legal);
            List<Norm> best = new ArrayList<>();
            int bestScore = Integer.MAX_VALUE;
            for (Norm n : legal) {
                int score = trapScore(g, c, n, victim);
                if (score < bestScore) {
                    bestScore = score;
                    best.clear();
                }
                if (score == bestScore) best.add(n);
            }
            return any(rng, best);
        };
    }

    public static void main(String[] args) {
        Game g = GameLoader.loadGameFromFile(new File(args[0]));
        if (args[1].equals("replay")) {
            String[] moves = Arrays.copyOfRange(args, 2, args.length);
            int[] played = {0};
            String line = play(g, scripted(moves, played));
            if (played[0] < moves.length) {
                throw new IllegalStateException("game over after " + played[0] + " of " + moves.length + " moves");
            }
            System.out.println(line);
            return;
        }
        long seed = Long.parseLong(args[1]);
        int games = Integer.parseInt(args[2]);
        Random rng = new Random(seed);
        String mode = args.length > 3 ? args[3] : "random";
        for (int gi = 0; gi < games; gi++) {
            Picker picker = switch (mode) {
                case "random" -> (c, legal, ply) -> any(rng, legal);
                case "king" -> nearKing(rng);
                case "stone" -> stoneFirst(rng);
                case "trap" -> trap(g, rng, 1 + gi % 2);
                default -> throw new IllegalArgumentException("unknown mode " + mode);
            };
            System.out.println(play(g, picker));
        }
    }
}
