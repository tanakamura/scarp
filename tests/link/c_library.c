int lib_data[3]={1,22,3}; __thread int other_tls=50; int exported_to_lib(int);
int lib_fn(int x){ return exported_to_lib(x)+lib_data[2]; } int lib_cb(int(*f)(int)){ return f(7)+lib_data[0]; } int (*lib_ptr)(int)=lib_fn;
