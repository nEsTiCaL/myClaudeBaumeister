package p1;

public class Konto {
    public static final int KONSTANTE = 1;
    private int saldo;

    public Konto(int saldo) {
        this.saldo = saldo;
    }

    public static Konto neu(int saldo) {
        return new Konto(saldo);
    }

    public void einzahlen(int betrag) {
        this.saldo = this.saldo + betrag;
    }
}
