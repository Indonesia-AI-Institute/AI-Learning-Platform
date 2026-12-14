package service

// MsgOnlyStudentWrites refuses a message from anyone but the chat's
// student: teachers and admins read a student's chat, never write in it.
const MsgOnlyStudentWrites = "Only the student can send messages in this chat."
