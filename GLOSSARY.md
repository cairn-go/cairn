# Cairn

A framework for applications made of modules. These are the words to use in code, documents and pages.

## Applications

**Cairn**:
The framework, the counterpart of ABP. It knows nothing of the applications built on it.

**Application**:
What is built on Cairn and runs for users of its own.
_Avoid_: App (that is its React part), solution

**Module**:
A part of an application that is ported, changed and reused as a whole, from its data to its pages.
_Avoid_: Plugin, package (a package is a Go or React package)

**Host**:
The program that puts modules together and runs them. Each application has its own, which starts from the package `hosting`: that one is never called "the host".

**Setting**:
A value that whoever runs an application gives to its host, by an environment variable.
_Avoid_: Option (that of a module, which the code of the host gives)

**App**:
The React part of an application, which puts the pages of its modules together.

**Contracts**:
What a module offers to others: its services, their data and its permissions.
_Avoid_: Public API

**Integration service**:
A service of a module's contracts for other modules only, which no route exposes.

**Shell**:
What every app has around the pages of its modules, in the package `@cairn-go/shell`: the current user, the routes, the menu and the frame.

**Frame**:
What shows around a page: the menu, the user, the way home. The app may choose another one for some pages.
_Avoid_: Layout

**Slot**:
A place that a module's page leaves for a part of another module. The shell fills those of `identity`, and the app, in its frame, those of its own modules.

**Unit of work**:
The changes that are saved together or not at all, across modules too.
_Avoid_: Transaction (that of the database, which carries it)

**Domain event**:
Something that happened to an aggregate and that the same unit of work reacts to.
_Avoid_: Message, notification

**Porting sheet**:
The `PORTING.md` of a package or module: what is kept, adapted or dropped of its ABP original, and why.

## People and access

**Account**:
What a person signs in with. The identity provider holds it, not the application.

**User**:
A person as the application knows them: a copy of the name and email of their account, with their roles.

**Role**:
A named set of permissions given to users.

**Permission**:
The right to do one thing in the administration of the application. Permissions form a tree.

**Grant**:
A permission given to a role or to a user.

**Administrator**:
A user who has the static role `admin`.
