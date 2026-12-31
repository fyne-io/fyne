//go:build !darwin

package glfw

// listenForOpen is not needed on systems that pass what to open on the command line.
func listenForOpen() {
}
