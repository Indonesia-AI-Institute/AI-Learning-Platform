package service

// MsgSessionInactive is the ValueError for chatting in an ended session;
// the HTTP layer answers it with 400 rather than the 404 of other
// ValueErrors on that route.
const MsgSessionInactive = "Session is not active."
