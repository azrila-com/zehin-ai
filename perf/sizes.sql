-- The sizes that decide the loading time of the web app. Counts and bytes only: no
-- name and no content leaves the database. Projects and threads are numbered by size.
--
--   psql "$DATABASE_URL" -f perf/sizes.sql
--
-- Run it on a real database and on the test database of perf/seed.mjs to see whether
-- the test data is close to real use.

\pset footer off

\echo 'Chat of every project: what GET /api/projects/{project}/chat reads'
with chat as (
    select project_id, count(*) as messages, coalesce(sum(octet_length(body)), 0) as body_bytes
    from messages where thread_id is null group by project_id
), work as (
    select project_id, count(*) as steps,
           coalesce(sum(octet_length(log::text) + octet_length(output)), 0) as log_bytes
    from steps where thread_id is null group by project_id
), lines as (
    select project_id, count(*) as threads, coalesce(sum(octet_length(assignment)), 0) as assignment_bytes
    from threads group by project_id
)
select row_number() over (order by coalesce(chat.messages, 0) desc) as project,
       coalesce(chat.messages, 0) as messages,
       pg_size_pretty(coalesce(chat.body_bytes, 0)) as message_text,
       coalesce(work.steps, 0) as steps,
       pg_size_pretty(coalesce(work.log_bytes, 0)) as step_logs_read_and_dropped,
       coalesce(lines.threads, 0) as threads,
       pg_size_pretty(coalesce(lines.assignment_bytes, 0)) as assignments
from projects
left join chat on chat.project_id = projects.id
left join work on work.project_id = projects.id
left join lines on lines.project_id = projects.id
order by 2 desc;

\echo 'The 15 longest threads: what GET /api/projects/{project}/threads/{thread} reads'
with talk as (
    select thread_id, count(*) as messages, coalesce(sum(octet_length(body)), 0) as body_bytes
    from messages where thread_id is not null group by thread_id
), work as (
    select thread_id, count(*) as steps,
           coalesce(sum(octet_length(log::text) + octet_length(output)), 0) as log_bytes,
           coalesce(max(jsonb_array_length(log)), 0) as most_log_entries_of_a_step
    from steps where thread_id is not null group by thread_id
)
select row_number() over (order by coalesce(talk.messages, 0) desc) as thread,
       coalesce(talk.messages, 0) as messages,
       pg_size_pretty(coalesce(talk.body_bytes, 0)) as message_text,
       coalesce(work.steps, 0) as steps,
       pg_size_pretty(coalesce(work.log_bytes, 0)) as step_logs_read_and_dropped,
       coalesce(work.most_log_entries_of_a_step, 0) as most_log_entries_of_a_step
from threads
left join talk on talk.thread_id = threads.id
left join work on work.thread_id = threads.id
order by 2 desc
limit 15;

\echo 'Messages per thread'
with talk as (
    select threads.id, count(messages.id) as messages
    from threads left join messages on messages.thread_id = threads.id group by threads.id
)
select count(*) as threads,
       percentile_disc(0.5) within group (order by messages) as median,
       percentile_disc(0.9) within group (order by messages) as nine_of_ten_below,
       max(messages) as longest
from talk;

\echo 'Length of one message, in bytes'
select count(*) as messages,
       percentile_disc(0.5) within group (order by octet_length(body)) as median,
       percentile_disc(0.9) within group (order by octet_length(body)) as nine_of_ten_below,
       max(octet_length(body)) as longest
from messages;

\echo 'Context of every project: what GET /api/projects/{project}/context lists'
select row_number() over (order by count(files.id) desc) as project,
       (select count(*) from memories where memories.project_id = projects.id) as memories,
       (select count(*) from instructions where instructions.project_id = projects.id) as instructions,
       count(files.id) as files,
       pg_size_pretty(coalesce(sum(files.size), 0)) as file_bytes
from projects left join files on files.project_id = projects.id
group by projects.id
order by 4 desc;

\echo 'Tables'
select relname as "table", n_live_tup as rows, pg_size_pretty(pg_total_relation_size(relid)) as size
from pg_stat_user_tables
order by pg_total_relation_size(relid) desc
limit 12;
