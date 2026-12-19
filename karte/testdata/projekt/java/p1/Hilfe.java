package p1;

public interface Hilfe {
    static void hilf() {
    }

    default void standard() {
        hilf();
    }
}
