package model_test

import (
	"fmt"

	"github.com/davidillanis/issora-gore/model"
	"github.com/davidillanis/issora-gore/rest"
)

func ExampleValidationDetails() {
	violations := []model.Violation{
		{Field: "name", Message: "must not be blank"},
		{Message: "Dates must be in chronological order"},
		{Field: "name", Message: "must be at least 2 characters"},
	}
	validation := rest.Validation{Details: model.ValidationDetails(violations)}
	for _, detail := range validation.Details {
		fmt.Println(detail)
	}

	// Output:
	// name: must not be blank
	// Dates must be in chronological order
	// name: must be at least 2 characters
}
