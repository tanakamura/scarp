// The pipeline after loading: resolve, check, lower, generate.
// Program constructor: allocates the program lists and the primitive types.
package check

func Vcontext() (*VProgram, error) {
	p := new(VProgram)
	p.RootModule = &VModule{}
	for i := 0; i < 20; i++ {
		k := i
		if i >= 11 && i <= 18 {
			k = 0
		}
		t := vtype_new(k, "", nil, nil)
		p.Primitives = append(p.Primitives, t)
		if k != 0 {
			if err := vlayout(p, t, nil); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}
