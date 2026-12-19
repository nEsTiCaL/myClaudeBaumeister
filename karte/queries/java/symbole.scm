; Symbole fuer Java. Mitglieder haengen nur an Rumpf-Patterns benannter Typen,
; damit Lambdas und anonyme Klassen keine Symbole erzeugen. Verschachtelte
; Typen und ihre Mitglieder bekommen ihren vollen Elternteil im Go-Nachlauf
; ueber Byte-Bereiche (Parent-Schluessel in der Query ist nur der Hinweis).

(class_declaration
  name: (identifier) @name
  type_parameters: (type_parameters)? @signature
  superclass: (superclass)? @signature
  interfaces: (super_interfaces)? @signature) @definition.class

(interface_declaration
  name: (identifier) @name
  type_parameters: (type_parameters)? @signature
  (extends_interfaces)? @signature) @definition.interface

(enum_declaration
  name: (identifier) @name
  interfaces: (super_interfaces)? @signature) @definition.enum

(record_declaration
  name: (identifier) @name
  type_parameters: (type_parameters)? @signature
  parameters: (formal_parameters)? @signature
  interfaces: (super_interfaces)? @signature) @definition.record

(annotation_type_declaration
  name: (identifier) @name) @definition.annotation

; ---- Mitglieder in class_body (class, record und innere Klassen) ----
(class_declaration
  name: (identifier) @parent
  body: (class_body
    (method_declaration
      name: (identifier) @name
      parameters: (formal_parameters) @signature) @definition.method))

(class_declaration
  name: (identifier) @parent
  body: (class_body
    [(constructor_declaration
       name: (identifier) @name
       parameters: (formal_parameters) @signature)
     (compact_constructor_declaration
       name: (identifier) @name)] @definition.constructor))

(class_declaration
  name: (identifier) @parent
  body: (class_body
    (field_declaration
      (variable_declarator name: (identifier) @name) @definition.field)))

(record_declaration
  name: (identifier) @parent
  body: (class_body
    (method_declaration
      name: (identifier) @name
      parameters: (formal_parameters) @signature) @definition.method))

(record_declaration
  name: (identifier) @parent
  body: (class_body
    [(constructor_declaration
       name: (identifier) @name
       parameters: (formal_parameters) @signature)
     (compact_constructor_declaration
       name: (identifier) @name)] @definition.constructor))

(record_declaration
  name: (identifier) @parent
  body: (class_body
    (field_declaration
      (variable_declarator name: (identifier) @name) @definition.field)))

; ---- Mitglieder in interface_body ----
(interface_declaration
  name: (identifier) @parent
  body: (interface_body
    (method_declaration
      name: (identifier) @name
      parameters: (formal_parameters) @signature) @definition.method))

(interface_declaration
  name: (identifier) @parent
  body: (interface_body
    (constant_declaration
      (variable_declarator name: (identifier) @name) @definition.field)))

; ---- Mitglieder in enum_body ----
(enum_declaration
  name: (identifier) @parent
  body: (enum_body
    (enum_constant name: (identifier) @name) @definition.enum_constant))

(enum_declaration
  name: (identifier) @parent
  body: (enum_body
    (enum_body_declarations
      (method_declaration
        name: (identifier) @name
        parameters: (formal_parameters) @signature) @definition.method)))

(enum_declaration
  name: (identifier) @parent
  body: (enum_body
    (enum_body_declarations
      (constructor_declaration
        name: (identifier) @name
        parameters: (formal_parameters) @signature) @definition.constructor)))

(enum_declaration
  name: (identifier) @parent
  body: (enum_body
    (enum_body_declarations
      (field_declaration
        (variable_declarator name: (identifier) @name) @definition.field))))

; ---- Mitglieder in annotation_type_body ----
(annotation_type_declaration
  name: (identifier) @parent
  body: (annotation_type_body
    (constant_declaration
      (variable_declarator name: (identifier) @name) @definition.field)))
