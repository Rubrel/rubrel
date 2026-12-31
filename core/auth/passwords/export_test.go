package passwords

// real is what a hash takes on a server.
var real = today

// Cost sets what a hash takes, for the tests that hash often, and returns what puts it back.
func Cost(memory, passes uint32) (restore func()) {
	before := today
	today = cost{memory: memory, passes: passes, threads: 1}
	return func() { today = before }
}

// CostOfAServer is Cost, with what a hash takes on a server.
func CostOfAServer() (restore func()) { return Cost(real.memory, real.passes) }

// Busy takes every turn at hashing until release is called.
func (s *Service) Busy() (release func()) {
	for range hashing {
		s.turns <- struct{}{}
	}
	return func() {
		for range hashing {
			<-s.turns
		}
	}
}
