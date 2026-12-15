package tray

type Actions struct {
	Toggle func()
	Open   func()
	Exit   func()
	Failed func(error)
}
