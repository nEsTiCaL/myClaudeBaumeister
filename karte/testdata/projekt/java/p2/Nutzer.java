package p2;

import p1.Aussen;
import p1.Farbe;
import p1.Hilfe;
import p1.Konto;
import p1.*;
import static p1.Hilfe.hilf;
import static p1.Konto.neu;
import java.util.function.Consumer;
import java.util.*;

public class Nutzer implements Hilfe {
    private Konto konto = new Konto(1);
    private Paar paar = new Paar();

    public void lauf() {
        Konto k = new Konto(2);
        k.einzahlen(3);
        neu(4);
        hilf();
        Konto.neu(5);
        p1.Konto.neu(6);
        Farbe f = Farbe.ROT;
        int w = f.wert();
        this.standard();
        Paar p = new Paar();
        p.mach();
        Punkt punkt = new Punkt(1, 2);
        int s = punkt.summe();
        Aussen.Innen innen = new Aussen.Innen();
        innen.innen();
        Aussen.helfen();
        Consumer<Konto> c = Konto::einzahlen;
        Runnable r = () -> k.einzahlen(7);
        String a = "einzahlen";
        String b = """
                einzahlen
                """;
        String d = "bitte einzahlen";
        int x = konto.saldo;
        int y = Konto.KONSTANTE;
    }
}
