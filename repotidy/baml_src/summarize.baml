
class QuestionAnswer {
  questions string
  answers string
}

function Summarize(text: string) -> QuestionAnswer[] {
  client Cerebras
  prompt #"
主な主張をリストにし、それに対応する質問を作成してください
その上で、これらの質問を見出しに、答えを1段落で説明して

    The text is:
    {{ text }}

    {{ ctx.output_format }}
"#
}

test Summarize1() {
    functions [Summarize]
    args {
      text #"
your editor. So here is how it
1:16
works. It first reads your PRD or
1:18
product spec directly from your cloud
1:20
codes context. It autogenerates a
1:22
complete test plan based on your app's
1:24
logic. Then it writes front end and
1:26
backend test cases automatically and
1:29
runs them in the cloud. Then it detects
1:31
the broken or missing features. And
1:33
finally it tells cloud code exactly what
1:36
to fix. All right let's jump into our
Repo overview (Product Hunt Velt Example)
1:39
actual workflow. For this demo I will
1:41
use this repo. So it is a collaborative
1:43
production style app built with NexJS
1:46
build tailwind and radics UI. I felt
1:48
this is a great example because it has
1:50
UI state logic API routes and user
1:54
flows. I have already cloned the repo
1:55
and opened it in my cursor editor and I
1:58
have opened the cloud code in the
1:59
terminal as you can see here. Also, if
2:02
you are not comfortable with the
2:03
terminal version, you can use cloud
2:05
codes VS code extension which gives you
2:08
a chat like interface like we are
2:09
habituated with cursor. You can see here
2:12
this is the interface that you get. But
2:14
I prefer the terminal version. So I will
2:16
just open the terminal one. Now let's go
Step 1: Start with a clear plan
2:18
through the steps one by one. First
2:20
start with a clear plan. I have seen a
2:23
lot of folks open cloud and say build
2:25
this, build that and let it jump
2:27
straight into the code. But that is the
2:29
fastest way to get broken flows, missing
2:32
states and half implemented features.
2:35
Instead, I always start by asking clude
2:37
for a detailed step-by-step plan for the
2:40
feature that I want to implement. And
2:42
once it generates a plan, I review it,
2:44
add some improvements, and make it
2:46
according to the way I want to implement
2:48
the feature. And only when the plan is
2:51
crystal clear, I let Claude write the
2:53
code. This one extra step can actually
2:55
reduce a lot of potential bugs or
2:58
missing features that we can get while
3:00
building with cloud code. Now let's see
3:02
an example. Okay, so now I have opened
3:05
the product clone website. So as you can
3:08
see here the website is pretty much
3:09
static. I haven't added much details and
3:12
much dynamic elements here. So you can
3:15
see that the upboard button is also
3:17
static. It is not working. If I click
3:19
it, it is not changing. But ideally, it
3:22
should change to 241 to 242 and the
3:25
upote button should change the straight
3:27
to uploaded. But currently it is not
3:29
working like that. So now we will ask
3:31
clot code to implement this feature. So
3:34
let me write the prompt here. Okay. So
3:38
you can see that what I have mentioned
3:39
is create a plan for the static upward
3:42
button changes. default is 241 points
3:45
and once we click it should be 242
3:48
points and the basic logics that I don't
3:51
need to mention you again and again. So
3:53
you can see that it has started with
3:55
taking the ENB from cursor itself
3:58
and it is just exploring the code where
4:01
it is situated and awesome it has
4:03
created the implementation plan here uh
4:06
as you can see here.
4:09
So dynamic output toggle where the
4:12
location what it needs to change
4:16
and then you can see that UI changes and
4:20
all the other changes we need to do here
4:22
everything is mentioned that
4:25
so the UI changes the state changes the
4:29
API logic changes
4:32
and the key H cases and consideration we
4:34
need to have here so now we have the
4:37
plan the next step will be asking CL to
4:40
implement the feature based on this
4:42
plan. So let me write it. Okay. So it
4:46
has started
4:48
and you can see it has started making
4:50
the changes.
4:51
[Music]
4:53
So we just accept it
4:55
and awesome it has implemented as you
4:58
can see all the files it had changed all
5:00
the logics it had changed. So here is a
5:02
quick summary of it. You can quickly
5:04
review that and see if everything is
5:07
according to your plan or not.
5:10
So we can see the UI changes made the
5:12
state changes API logics and HS handled
5:16
as well. And now to test it all we need
5:18
to do is npm rundev.
5:21
So we will do that and let us open the
5:24
project again. Let's see if the upboard
5:26
button is working or not. So I will just
5:28
click it and awesome as you can see here
5:31
it has working. The state has changed
5:34
and if I click again it also comes back
5:37
to the previous state. So this is really
5:39
good. So it has implemented the feature.
5:42
Now let's move forward to the next step.
Step 2: Automated TDD with TestSprite MCP
5:44
So the next one is use testdriven
5:46"#
}
}
