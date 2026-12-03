import enum

from pydantic import BaseModel, EmailStr, Field


class RegistrationRole(str, enum.Enum):
    """The roles anyone may register as: UserRole without ADMIN.

    A separate enum rather than UserRole itself (which includes ADMIN since
    the admin role was added for the Go backend), so the 422 for any other
    value stays "Input should be 'student' or 'teacher'".
    """

    STUDENT = "student"
    TEACHER = "teacher"


class RegisterRequest(BaseModel):
    full_name: str = Field(
        ...,
        min_length=1,
        max_length=255,
        example="John Doe",
    )

    email: EmailStr = Field(
        ...,
        example="john@example.com",
    )

    password: str = Field(
        ...,
        min_length=8,
        example="strongpassword123",
    )

    role: RegistrationRole
