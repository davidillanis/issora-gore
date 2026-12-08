// Package model contains Issora's framework-independent integration contracts.
package model

import "fmt"

type Application struct {
	ID   *int32  `json:"id"`
	Role *string `json:"role"`
}

type UserResponse struct {
	ID            *UUID          `json:"id"`
	Name          *string        `json:"name"`
	LastName      *string        `json:"lastName"`
	DNI           *string        `json:"dni"`
	Phone         *string        `json:"phone"`
	BirthDate     *LocalDate     `json:"birthDate"`
	Address       *string        `json:"address"`
	Email         *string        `json:"email"`
	Enabled       bool           `json:"enabled"`
	EmailVerified bool           `json:"emailVerified"`
	CreatedAt     *LocalDateTime `json:"createdAt"`
	UpdatedAt     *LocalDateTime `json:"updatedAt"`
}

type DeviceRequest struct {
	DeviceID    *string `json:"deviceId"`
	DeviceModel *string `json:"deviceModel"`
	FCMToken    *string `json:"fcmToken"`
	OSType      *OSType `json:"osType"`
}

type NotificationAnyRequest struct {
	Tokens []*string `json:"tokens"`
	Title  *string   `json:"title"`
	Body   *string   `json:"body"`
}

type NotificationRequest struct {
	Token *string `json:"token"`
	Title *string `json:"title"`
	Body  *string `json:"body"`
}

type NotificationUsersRequest struct {
	UserIDs []*UUID `json:"userIds"`
	Title   *string `json:"title"`
	Body    *string `json:"body"`
}

type TransferRequest struct {
	UserSenderID   *UUID    `json:"userSenderId"`
	UserReceiverID *UUID    `json:"userReceiverId"`
	Amount         *Decimal `json:"amount"`
	Description    *string  `json:"description"`
}

type UserCreateRequest struct {
	Name          *string   `json:"name"`
	LastName      *string   `json:"lastName"`
	Phone         *string   `json:"phone"`
	Email         *string   `json:"email"`
	EmailVerified *bool     `json:"emailVerified"`
	Application   StringSet `json:"application"`
}

type UserPersonCreateRequest struct {
	Name        *string    `json:"name"`
	LastName    *string    `json:"lastName"`
	DNI         *string    `json:"dni"`
	Phone       *string    `json:"phone"`
	BirthDate   *LocalDate `json:"birthDate"`
	Address     *string    `json:"address"`
	Email       *string    `json:"email"`
	Application StringSet  `json:"application"`
}

type UserUpdateRequest struct {
	Name     *string `json:"name"`
	LastName *string `json:"lastName"`
	Phone    *string `json:"phone"`
	Enabled  *bool   `json:"enabled"`
}

type WalletAdjustmentRequest struct {
	UserID         *UUID    `json:"userId"`
	Amount         *Decimal `json:"amount"`
	Message        *string  `json:"message"`
	IdempotencyKey *string  `json:"idempotencyKey"`
}

type NotificationAnyResponse struct {
	SuccessCount int32         `json:"successCount"`
	FailureCount int32         `json:"failureCount"`
	Responses    []*SendResult `json:"responses"`
}

type SendResult struct {
	Successful   bool    `json:"successful"`
	MessageID    *string `json:"messageId"`
	ErrorCode    *string `json:"errorCode"`
	ErrorMessage *string `json:"errorMessage"`
}

type WalletResponse struct {
	ID               *UUID          `json:"id"`
	Balance          *Decimal       `json:"balance"`
	AvailableBalance *Decimal       `json:"availableBalance"`
	BlockedBalance   *Decimal       `json:"blockedBalance"`
	Currency         *string        `json:"currency"`
	Version          *int64         `json:"version"`
	Status           *string        `json:"status"`
	CreatedAt        *LocalDateTime `json:"createdAt"`
	UpdatedAt        *LocalDateTime `json:"updatedAt"`
}

type WalletTransactionResponse struct {
	ID                *UUID          `json:"id"`
	Amount            *Decimal       `json:"amount"`
	BalanceBefore     *Decimal       `json:"balanceBefore"`
	BalanceAfter      *Decimal       `json:"balanceAfter"`
	IdempotencyKey    *string        `json:"idempotencyKey"`
	Description       *string        `json:"description"`
	ExternalReference *string        `json:"externalReference"`
	PaymentMethod     *string        `json:"paymentMethod"`
	Type              *string        `json:"type"`
	Status            *string        `json:"status"`
	CreatedAt         *LocalDateTime `json:"createdAt"`
}

type User struct {
	UserResponse
	Applications []*Application `json:"applications"`
}

// String exposes only the operational fields used in Java's UserPort.toString.
func (u User) String() string {
	id := "null"
	if u.ID != nil && u.ID.Valid() {
		id = string(*u.ID)
	}
	return fmt.Sprintf("UserPort{id=%s, enabled=%t}", id, u.Enabled)
}

// ToUserResponseProjection copies personal data and omits applications and roles.
func (u User) ToUserResponseProjection() UserResponse { return u.UserResponse.clone() }

// ToPartialUser copies the response fields and leaves Applications nil.
func (u UserResponse) ToPartialUser() User { return User{UserResponse: u.clone()} }

func (u UserResponse) clone() UserResponse {
	u.ID = copyPointer(u.ID)
	u.Name = copyPointer(u.Name)
	u.LastName = copyPointer(u.LastName)
	u.DNI = copyPointer(u.DNI)
	u.Phone = copyPointer(u.Phone)
	u.BirthDate = copyPointer(u.BirthDate)
	u.Address = copyPointer(u.Address)
	u.Email = copyPointer(u.Email)
	u.CreatedAt = copyPointer(u.CreatedAt)
	u.UpdatedAt = copyPointer(u.UpdatedAt)
	return u
}

func copyPointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
