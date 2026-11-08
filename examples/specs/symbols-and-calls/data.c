/* The C side of the exported V: it names the SCARP storage by its symbols. */
extern long spec_counter;
extern int spec_table[3];

long spec_bump(long by) { spec_counter += by; return spec_counter + spec_table[2]; }
