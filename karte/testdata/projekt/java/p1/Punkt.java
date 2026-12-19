package p1;

public record Punkt(int x, int y) {
    public int summe() {
        return x + y;
    }
}
