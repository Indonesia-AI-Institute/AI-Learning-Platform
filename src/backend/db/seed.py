"""Idempotent database seed script for all application tables.

Run inside the API container:
    docker compose exec -T api python - < src/backend/db/seed.py
Or locally from src/:
    PYTHONPATH=. uv run --project backend python -m backend.db.seed
"""

import asyncio
import sys
import uuid
from datetime import datetime, timedelta, timezone

from sqlalchemy import func, select, text

from backend.auth.security import hash_password
from backend.core.config import settings
from backend.db.session import AsyncSessionLocal
from backend.models import (
    ChatHistory,
    ChatSession,
    Class,
    Course,
    Enrollment,
    PromptClassification,
    SessionAnalytics,
    Task,
    TokenBlacklist,
    User,
)
from backend.models.chat_history import MessageRole, MessageStatus
from backend.models.user import UserRole, UserStatus

DEFAULT_PASSWORD = "Password123!"


async def seed(reset: bool = False) -> None:
    if reset and settings.ENVIRONMENT == "production":
        print("Refusing to --reset with ENVIRONMENT=production.", file=sys.stderr)
        raise SystemExit(1)

    async with AsyncSessionLocal() as db:
        if reset:
            await db.execute(
                text(
                    "TRUNCATE TABLE "
                    "prompt_classifications, session_analytics, chat_histories, "
                    "chat_sessions, enrollments, tasks, classes, courses, "
                    "token_blacklist, users CASCADE"
                )
            )
            await db.commit()
        else:
            existing_courses = await db.scalar(select(func.count(Course.id)))
            if existing_courses and existing_courses > 0:
                print(f"Database already has {existing_courses} course(s); skipping seed.")
                return

        now = datetime.now(timezone.utc)
        pw_hash = hash_password(DEFAULT_PASSWORD)

        async def get_or_create_user(
            full_name: str,
            email: str,
            role: UserRole,
            status: UserStatus = UserStatus.ACTIVE,
        ) -> User:
            existing = await db.scalar(select(User).where(User.email == email))
            if existing:
                return existing
            user = User(
                id=uuid.uuid4(),
                full_name=full_name,
                email=email,
                hashed_password=pw_hash,
                role=role,
                # Without this the server_default makes every seeded row
                # PENDING, and the Go API (the one the web app runs against)
                # refuses a pending account with a coded 403 on sign-in.
                # must_change_password is already false by default; setting it
                # here documents that seeded accounts are immediately usable.
                status=status,
                must_change_password=False,
            )
            db.add(user)
            return user

        # 1. Users (1 admin, 2 teachers, 2 students)
        admin = await get_or_create_user("Ratna Dewi", "admin@example.com", UserRole.ADMIN)
        teacher1 = await get_or_create_user("Dr. Sarah Jenkins", "teacher@example.com", UserRole.TEACHER)
        teacher2 = await get_or_create_user("Prof. Budi Santoso", "teacher2@example.com", UserRole.TEACHER)
        student1 = await get_or_create_user("Alice Pratama", "student@example.com", UserRole.STUDENT)
        student2 = await get_or_create_user("Bob Wijaya", "student2@example.com", UserRole.STUDENT)
        await db.flush()

        # 2. Courses
        course1 = Course(
            id=uuid.uuid4(),
            title="Introduction to Python Programming",
            description="Foundational programming concepts: functions, recursion, data structures, and algorithms.",
            teacher_id=teacher1.id,
            is_active=True,
        )
        course2 = Course(
            id=uuid.uuid4(),
            title="Machine Learning Foundations",
            description="Supervised and unsupervised learning, gradient descent, and model evaluation.",
            teacher_id=teacher2.id,
            is_active=True,
        )
        db.add_all([course1, course2])
        await db.flush()

        # 3. Classes
        class1 = Class(
            id=uuid.uuid4(),
            name="CS101 - Fall 2026 (Section A)",
            description="Morning cohort for Python fundamentals.",
            course_id=course1.id,
            is_active=True,
        )
        class2 = Class(
            id=uuid.uuid4(),
            name="ML201 - Fall 2026 (Section A)",
            description="Applied ML lab section.",
            course_id=course2.id,
            is_active=True,
        )
        db.add_all([class1, class2])
        await db.flush()

        # 4. Enrollments
        enrollments = [
            Enrollment(id=uuid.uuid4(), student_id=student1.id, class_id=class1.id),
            Enrollment(id=uuid.uuid4(), student_id=student2.id, class_id=class1.id),
            Enrollment(id=uuid.uuid4(), student_id=student1.id, class_id=class2.id),
        ]
        db.add_all(enrollments)
        await db.flush()

        # 5. Tasks
        task1 = Task(
            id=uuid.uuid4(),
            title="Recursion & Base Cases",
            description="Write a recursive function to compute Fibonacci numbers and explain the base case and call stack.",
            due_date=now + timedelta(days=7),
            course_id=course1.id,
            class_id=class1.id,
            is_active=True,
        )
        task2 = Task(
            id=uuid.uuid4(),
            title="Binary Search Implementation",
            description="Implement iterative and recursive binary search on a sorted list and analyze O(log n) complexity.",
            due_date=now + timedelta(days=14),
            course_id=course1.id,
            class_id=class1.id,
            is_active=True,
        )
        task3 = Task(
            id=uuid.uuid4(),
            title="Linear Regression Gradient Descent",
            description="Derive and implement batch gradient descent for single-variable linear regression.",
            due_date=now + timedelta(days=10),
            course_id=course2.id,
            class_id=class2.id,
            is_active=True,
        )
        db.add_all([task1, task2, task3])
        await db.flush()

        # 6. Chat Sessions
        session1 = ChatSession(
            id=uuid.uuid4(),
            student_id=student1.id,
            task_id=task1.id,
            title="Understanding recursion base cases",
            is_active=True,
        )
        session2 = ChatSession(
            id=uuid.uuid4(),
            student_id=student2.id,
            task_id=task1.id,
            title="Fibonacci solution help",
            is_active=True,
        )
        session3 = ChatSession(
            id=uuid.uuid4(),
            student_id=student1.id,
            task_id=task3.id,
            title="Gradient descent learning rate",
            is_active=False,
            ended_at=now - timedelta(hours=2),
        )
        db.add_all([session1, session2, session3])
        await db.flush()

        # 7. Chat Histories + 8. Prompt Classifications
        conversations = [
            # Session 1: Alice learning conceptually (explanation, feedback, step_by_step, example)
            (
                session1,
                student1,
                task1,
                [
                    (
                        MessageRole.USER,
                        "Can you explain why a recursive function needs a base case, and give a simple example?",
                        {"is_explanation": True, "is_example": True},
                        18,
                        0,
                        0,
                    ),
                    (
                        MessageRole.ASSISTANT,
                        "A base case stops the recursion from calling itself indefinitely. For example, in `factorial(n)`, `if n <= 1: return 1` terminates the chain.",
                        None,
                        18,
                        42,
                        620,
                    ),
                    (
                        MessageRole.USER,
                        "I wrote `if n == 0: return 0` and `if n == 1: return 1` for Fibonacci. Can you give me feedback on my attempt and walk me through step by step how `fib(4)` evaluates?",
                        {"is_feedback": True, "is_step_by_step": True},
                        36,
                        0,
                        0,
                    ),
                    (
                        MessageRole.ASSISTANT,
                        "Both base cases are correct! Stepping through `fib(4)`: it calls `fib(3) + fib(2)`, which expand down to `fib(1)` and `fib(0)` and sum back up to `3`.",
                        None,
                        36,
                        48,
                        710,
                    ),
                ],
            ),
            # Session 2: Bob mostly asking for direct answers / rewrites / summaries
            (
                session2,
                student2,
                task1,
                [
                    (
                        MessageRole.USER,
                        "Just give me the complete Python code for recursive Fibonacci.",
                        {"is_direct_answer": True},
                        12,
                        0,
                        0,
                    ),
                    (
                        MessageRole.ASSISTANT,
                        "Here is the recursive structure: `def fib(n): return n if n <= 1 else fib(n-1) + fib(n-2)`. Try tracing `fib(3)` to see how it works.",
                        None,
                        12,
                        38,
                        540,
                    ),
                    (
                        MessageRole.USER,
                        "Rewrite this explanation into a short 2-sentence summary I can paste in my report, and translate the key terms to Indonesian.",
                        {"is_rewrite": True, "is_summary": True, "is_translation": True},
                        24,
                        0,
                        0,
                    ),
                    (
                        MessageRole.ASSISTANT,
                        "Recursion solves a problem by breaking it into smaller subproblems until reaching a base case (*kasus dasar*). Each call waits on the call stack (*tumpukan panggilan*) until the base case returns.",
                        None,
                        24,
                        44,
                        680,
                    ),
                ],
            ),
            # Session 3: Alice on ML201 (brainstorm + explanation)
            (
                session3,
                student1,
                task3,
                [
                    (
                        MessageRole.USER,
                        "Let's brainstorm what happens if the learning rate alpha is too large vs too small in gradient descent.",
                        {"is_brainstorm": True, "is_explanation": True},
                        20,
                        0,
                        0,
                    ),
                    (
                        MessageRole.ASSISTANT,
                        "If alpha is too small, convergence is very slow. If alpha is too large, updates can overshoot the minimum and diverge.",
                        None,
                        20,
                        30,
                        590,
                    ),
                ],
            ),
        ]

        session_stats = {}
        for sess, stu, tsk, turns in conversations:
            prompt_lengths = []
            total_in = 0
            total_out = 0
            for idx, (role, content, signals, in_tok, out_tok, lat) in enumerate(turns):
                msg = ChatHistory(
                    id=uuid.uuid4(),
                    session_id=sess.id,
                    user_id=stu.id if role == MessageRole.USER else None,
                    role=role,
                    content=content,
                    message_index=idx,
                    status=MessageStatus.COMPLETED,
                    token_count=in_tok if role == MessageRole.USER else out_tok,
                    model_name="gpt-4o" if role == MessageRole.ASSISTANT else None,
                    provider_name="openrouter" if role == MessageRole.ASSISTANT else None,
                    input_tokens=in_tok,
                    output_tokens=out_tok,
                    latency_ms=lat,
                )
                db.add(msg)
                await db.flush()

                if role == MessageRole.USER:
                    prompt_lengths.append(len(content))
                    total_in += in_tok
                    pc = PromptClassification(
                        id=uuid.uuid4(),
                        chat_history_id=msg.id,
                        session_id=sess.id,
                        student_id=stu.id,
                        task_id=tsk.id,
                        is_direct_answer=signals.get("is_direct_answer", False),
                        is_explanation=signals.get("is_explanation", False),
                        is_step_by_step=signals.get("is_step_by_step", False),
                        is_example=signals.get("is_example", False),
                        is_rewrite=signals.get("is_rewrite", False),
                        is_feedback=signals.get("is_feedback", False),
                        is_summary=signals.get("is_summary", False),
                        is_translation=signals.get("is_translation", False),
                        is_brainstorm=signals.get("is_brainstorm", False),
                    )
                    db.add(pc)
                else:
                    total_out += out_tok

            session_stats[sess.id] = (sess, stu, tsk, prompt_lengths, total_in, total_out)

        # 9. Session Analytics
        for sess_id, (sess, stu, tsk, p_lens, total_in, total_out) in session_stats.items():
            sa = SessionAnalytics(
                id=uuid.uuid4(),
                chat_session_id=sess_id,
                user_id=stu.id,
                task_id=tsk.id,
                total_prompts=len(p_lens),
                avg_prompt_length=sum(p_lens) / len(p_lens) if p_lens else 0.0,
                session_duration_seconds=320,
                prompt_tokens=total_in,
                completion_tokens=total_out,
                total_tokens=total_in + total_out,
                finish_reason="stop",
            )
            db.add(sa)

        # 10. Token Blacklist (1 sample revoked token)
        revoked = TokenBlacklist(
            id=uuid.uuid4(),
            token="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.seed-revoked-sample-token",
            revoked_at=datetime.utcnow(),
        )
        db.add(revoked)

        await db.commit()
        print("Seeded all 10 application tables successfully.")
        print(f"Admin login: {admin.email} / {DEFAULT_PASSWORD}")


if __name__ == "__main__":
    reset_flag = "--reset" in sys.argv
    asyncio.run(seed(reset=reset_flag))
