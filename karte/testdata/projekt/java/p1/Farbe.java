package p1;

public enum Farbe {
    ROT(1),
    BLAU(2);

    private final int code;

    Farbe(int code) {
        this.code = code;
    }

    public int wert() {
        return code;
    }
}
