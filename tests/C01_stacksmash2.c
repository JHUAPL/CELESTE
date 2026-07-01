/*
 *	This program demonstrates a simple buffer overflow vulnerability.
 *	
 *	To exploit the vulnerability, run the program with a command line like:
 *		StackSmash.exe eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
 *	This will result in the return address on the stack of the print_results() function being overwritten with some 'e' characters.
 *	The program should crash.
 */

#include <stdio.h>
#include <string.h>

void print_results(char *copied_bytes, int copied_num);

int main(int argc, char *argv[])
{
	int i;
	char *arg;
	char copied_bytes[500];
	int copied_num = 0;

	arg = argv[1];
	for (i = 0; arg[i] != '\0'; i++) {
		// Checking for specific values here makes this program difficult to analyze for tools like XXXX
		if (arg[i] >= 'e' && arg[i] <= 'k') {
			copied_bytes[copied_num++] = arg[i];
		}
	}

	if (copied_num >= 20) {
		puts("SOLVED");
	}

    return 0;
}

