package a

import "testing"

func TestGood(t *testing.T) {
	// 📦 Given two numbers
	a, b := 1, 2

	// ⚡ When they are added
	sum := a + b

	// ✅ Then the sum is three
	if sum != 3 {
		t.Fatalf("sum = %d", sum)
	}
}

func TestGoodTable(t *testing.T) {
	cases := []int{1, 2}
	for _, c := range cases {
		t.Run("case", func(t *testing.T) {
			// 📦 Given a case from the table

			// ⚡ When it is doubled
			out := c * 2

			// ✅ Then it is even
			for _, v := range []int{out} {
				if v%2 != 0 {
					t.Errorf("odd: %d", v)
				}
			}
		})
	}
}

func TestNoMarkers(t *testing.T) { // want "test TestNoMarkers has no 📦 Given / ⚡ When / ✅ Then markers"
	if 1+1 != 2 {
		t.Fatal("math")
	}
}

func TestCodeBeforeGiven(t *testing.T) {
	x := 1 // want "code before 📦 Given"
	// 📦 Given a value
	y := x

	// ⚡ When it is read
	z := y

	// ✅ Then it is one
	if z != 1 {
		t.Fatal("z")
	}
}

func TestAssertionBeforeThen(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ⚡ When it is checked too early
	if x != 1 {
		t.Errorf("early") // want "assertion before ✅ Then"
	}

	// ✅ Then it is one
	if x != 1 {
		t.Fatal("x")
	}
}

func TestFatalOnSetupErrorBeforeThen(t *testing.T) {
	// 📦 Given a value that setup must produce
	x, err := setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	// ⚡ When it is doubled, and the step can fail
	y, err := double(x)
	if err != nil {
		t.Fatal(err)
	}

	// ✅ Then it is two
	if y != 2 {
		t.Errorf("y = %d", y)
	}
}

func TestFailNowBeforeThen(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ⚡ When it stops the test without a message
	if x != 1 {
		t.FailNow() // want "assertion before ✅ Then"
	}

	// ✅ Then it is one
	if x != 1 {
		t.Fatal("x")
	}
}

func TestCodeAfterThen(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ⚡ When it is doubled
	y := x * 2

	// ✅ Then it is two
	z := y // want "only assertions after ✅ Then"
	if z != 2 {
		t.Fatal("z")
	}
}

func TestWrongOrder(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ✅ Then it is one
	if x != 1 {
		t.Fatal("x")
	}

	// ⚡ When nothing happens // want "markers must be in the order 📦 Given, ⚡ When, ✅ Then"
	_ = x
}

func TestEmptySection(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ⚡ When nothing runs // want "⚡ When has no statement under it"

	// ✅ Then it is one
	if x != 1 {
		t.Fatal("x")
	}
}

func TestEmptyThen(t *testing.T) {
	// 📦 Given a value
	x := 1

	// ⚡ When it is read
	_ = x

	// ✅ Then nothing is checked // want "✅ Then has no statement under it"
}

func TestMissingWhen(t *testing.T) { // want "missing ⚡ When marker"
	// 📦 Given a value
	x := 1

	// ✅ Then it is one
	if x != 1 {
		t.Fatal("x")
	}
}

func setup() (int, error) { return 1, nil }

func double(x int) (int, error) { return x * 2, nil }

func helper(t *testing.T) {
	t.Fatal("helpers are not tests")
}
