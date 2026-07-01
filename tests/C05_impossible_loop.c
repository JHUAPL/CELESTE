#include <stdio.h>
int main(int argc, char *argv[]) {
    char* a = argv[1];
    int x = 0;
    int i = 0;
    for (;i < 5; i++) {
	    if (i > 3 && a[0] == 'y') {
		    i -= 5;
		    a[0] = 'n';
	    }
	    x++;
    }
    if (x == 11) {
    	puts("SOLVED: impossible");
    }
    return 0;
}

