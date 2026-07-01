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
	char copied_bytes[72];
	int copied_num = 0;

	arg = argv[1];
	// We limit it to 80 bytes here, meaning every single decision has to be correct
	for (i = 0; arg[i] != '\0' && i <= 80; i++) {
		// Checking for specific values here makes this program difficult to analyze for tools like XXXX
		if (arg[i] >= 'e' && arg[i] <= 'k') {
			copied_bytes[copied_num++] = arg[i];
		}
	}

	if (copied_num >= 80) {
		// Reaching this print is our goal
		puts("SOLVED");
	}

    return 0;
}


void print_results(char *copied_bytes, int copied_num) {
	char local_buf[50];
	memcpy(local_buf, copied_bytes, copied_num);
}

