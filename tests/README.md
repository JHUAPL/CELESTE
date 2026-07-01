# celtests

Test binaries for CELESTE!

Binaries beginning with "C" are computationally complex, meaning they contain many paths. This is the conventional challenge of "path explosion". "M" binaries test the modeling capabilities of an analysis program (this includes memory modeling, CFG building, libraries, binary loading, hardware devices, and so forth).


State complexity (C):

| **Sample**      | **Description**                                          | 
|-----------------|----------------------------------------------------------|
| C01_stacksmash2 | Classic stacksmash2, state explosion loop                |
| C02_ss2_exact   | ss2 but every loop decision has to be correct            |
| C03_ss2_g       | ss2 but two loops, and depending on memory and index val |
| C04_memcpy      | homegrown memcpy loop                                    |


Modeling complexity (M):

| **Sample**              | **Description**                                              |
|-------------------------|--------------------------------------------------------------|
| M01_easymem             | Checks `argv[1][0]` for a hardcoded byte value               |
| M02_indirect_jump_table | Budget vtable, CFG depends on user input and func table      |
| M03_crackme_libc_test   | Simple libc strcmp                                           |
| M04_pickmem             | User chooses three values from memory to satisfy constraints |
| M05_func_input          | Simple function call, testing CFG and subroutine handling    |
| M06_udw                 | User defined write; do we handle symbolic writes             |


Demo binaries, combining multiple problems (D):

| **Sample**        | **Description**                            |
|-------------------|--------------------------------------------|
| D01_pickmem_loops | Input bytes plus array of symbolic indices |


# Problems

## Symbolic writes

Essentially any symbolic writes will cause angr/mayhem (anyone using the "Mayhem memory model") to fail.

There is an angr mode that can help with this slightly (128 possible values per write), see: https://docs.angr.io/en/latest/advanced-topics/concretization_strategies.html

## Path explosions

In normal symbolic execution, each conditional causes two paths to spawn. If there are many conditionals, typically in a loop, this can become problematic quite quickly.
