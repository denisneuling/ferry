// A reduction of thumb.c's sizing: f64.select's result kept on the wasm
// operand stack across a call (fmax).
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
int main(int argc, char **argv) {
	double dw = atof(argv[1]), dh = atof(argv[2]);
	int rot = atoi(argv[3]);
	int swap = rot == 90 || rot == 270;
	double outw = swap ? dh : dw, outh = swap ? dw : dh;
	double k = fmax(outw, outh) > 640 ? 640 / fmax(outw, outh) : 1;
	outw *= k, outh *= k;
	int ow = (int)lround(outw), oh = (int)lround(outh);
	printf("%dx%d\n", ow, oh);
	return 0;
}
