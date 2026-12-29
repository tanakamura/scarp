;;; scarp-mode.el --- Major mode for SCARP source files -*- lexical-binding: t; -*-

;; Package-Requires: ((emacs "27.1"))
;; Keywords: languages

;;; Commentary:

;; Syntax highlighting, indentation, comment commands and Imenu for the
;; SCARP syntax (docs/language_spec/syntax-to-ast.md).
;;
;; Add this directory to `load-path', then load the mode:
;;
;;   (add-to-list 'load-path "/path/to/scarp/emacs")
;;   (require 'scarp-mode)
;;
;; Files ending in .scarp will use `scarp-mode' automatically.
;; Lines are indented with tabs, one per block level; customize
;; `scarp-indent-offset' to change how wide a tab is shown.  TAB indents a
;; line one level deeper than a line ending in `:', or as deep as the
;; statement before; pressing TAB again steps back out one level at a time.
;;
;; M-. (`xref-find-definitions') goes to the declaration of the name at point and
;; M-? (`xref-find-references') lists its uses, by name resolution, as
;; `scarpc refs' answers them.  Set `scarp-compiler' when scarpc is not on
;; `exec-path'.  The program is read from its entry file, which is recorded
;; in a file `.scarp-mode.conf' next to it:
;;
;;   (:entry "main.scarp")
;;
;; The entry is relative to the directory of `.scarp-mode.conf', which is
;; looked for in the directory of the file being edited and those above it.
;; When there is none, the first query asks for the entry file and writes
;; the conf next to it.  M-x scarp-set-entry asks again.
;;
;; scarpc reads the files from disk, so a modified buffer is offered for
;; saving before a query.

;;; Code:

(require 'prog-mode)
(require 'rx)
(require 'xref)
(require 'thingatpt)
(require 'cl-lib)
(require 'seq)
(require 'subr-x)

(defgroup scarp nil
  "Editing SCARP source code."
  :group 'languages)

(defcustom scarp-indent-offset 4
  "Width a tab is shown with; SCARP indents with tabs, one per level."
  :type 'natnum
  :safe #'natnump
  :group 'scarp)

(defcustom scarp-compiler "scarpc"
  "The scarpc program that answers `scarpc refs' for definitions and references."
  :type 'string
  :group 'scarp)

(defvar scarp-mode-syntax-table
  (let ((table (make-syntax-table)))
    (modify-syntax-entry ?_ "w" table)
    (modify-syntax-entry ?# "<" table)
    (modify-syntax-entry ?\n ">" table)
    (modify-syntax-entry ?\" "\"" table)
    (modify-syntax-entry ?\' "\"" table)
    (modify-syntax-entry ?\\ "\\" table)
    (modify-syntax-entry ?\( "()" table)
    (modify-syntax-entry ?\) ")(" table)
    (modify-syntax-entry ?{ "(}" table)
    (modify-syntax-entry ?} "){" table)
    (dolist (char '(?: ?& ?* ?$ ?^ ?@ ?% ?. ?- ?+ ?/ ?| ?~ ?< ?> ?= ?!))
      (modify-syntax-entry char "." table))
    table)
  "Syntax table for `scarp-mode'.")

(defconst scarp--identifier-regexp "[A-Za-z_][A-Za-z0-9_]*"
  "Regexp matching a SCARP identifier.")

(defun scarp--form-regexp (heads)
  "Return a regexp matching a form whose head is one of HEADS, capturing its name."
  (concat "(" (regexp-opt heads) "[ \t\r\n]+\\(" scarp--identifier-regexp "\\)"))

(defconst scarp--primitive-types
  '("void" "bool" "i8" "u8" "i16" "u16" "i32" "u32" "i64" "u64"
    "usize" "isize" "char" "f32" "f64")
  "Primitive type names.")

(defconst scarp-font-lock-keywords
  `((,(scarp--form-regexp '("F")) 1 font-lock-function-name-face)
    (,(scarp--form-regexp '("T" "R")) 1 font-lock-type-face)
    (,(scarp--form-regexp '("C")) 1 font-lock-constant-face)
    (,(scarp--form-regexp '("V")) 1 font-lock-variable-name-face)
    (,(scarp--form-regexp '("let" "storage")) 1 font-lock-variable-name-face)
    ;; name:Type pairs: the name is a binding, the type a type.
    (,(concat "\\_<\\(" scarp--identifier-regexp "\\):[*^]*\\(" scarp--identifier-regexp "\\)?")
     (1 font-lock-variable-name-face)
     (2 font-lock-type-face nil t))
    (,(concat "(" (regexp-opt '("F" "R" "T" "C" "V" "let" "storage" "set" "ret" "if"
                               "while" "break" "continue" "defer" "export"
                               "extern" "attr" "const" "slice" "array" "fn")
                  'symbols))
     1 font-lock-keyword-face)
    (,(regexp-opt scarp--primitive-types 'symbols) . font-lock-type-face)
    (,(regexp-opt '("true" "false" "null" "nan" "inf") 'symbols)
     . font-lock-constant-face)
    (,(regexp-opt '("aref" "offset" "ptrcast" "sizeof" "alignof" "record" "zero" "uninit"
                    "subslice" "cvt" "not" "align" "noreturn" "returns_twice"
                    "rne" "rtz" "rdn" "rup")
                  'symbols)
     . font-lock-builtin-face)
    ;; Operator heads and attached prefixes: (+ a b), @x, *p, &s, $v, ^v.
    (,(concat "(" (regexp-opt '("+" "-" "*" "/" "%" "&" "|" "^" "~" "<<" ">>"
                                "&&" "||" "==" "!=" "<" "<=" ">" ">=" ".")
                              t)
              "[ \t\r\n]")
     1 font-lock-builtin-face)
    (,(rx (any "@$&^*") (or (any "A-Za-z_(") (any "@$&^*")))
     0 font-lock-builtin-face)
    (,(rx (optional "-") symbol-start
          (or (seq "0x" (+ xdigit))
              (seq (+ digit)
                   (optional "." (+ digit))
                   (optional (any "eE") (optional (any "+-")) (+ digit))))
          symbol-end)
     . font-lock-constant-face))
  "Font lock rules for `scarp-mode'.")

(defconst scarp-imenu-generic-expression
  `(("Functions" ,(scarp--form-regexp '("F")) 1)
    ("Types" ,(scarp--form-regexp '("T" "R")) 1)
    ("Constants" ,(scarp--form-regexp '("C")) 1)
    ("External data" ,(scarp--form-regexp '("V")) 1))
  "Imenu expressions for SCARP declarations.")

(defconst scarp--block-head-regexp
  "\\(?:pub[ \t]+\\)?\\(?:F\\|R\\|E\\|static_if\\|if\\|elif\\|else\\|while\\|do\\)\\_>"
  "Regexp matching the start of a line that opens a block.")

(defun scarp--statement-indentation ()
  "Return the indentation of the statement holding the start of this line.
A line inside brackets continues the statement whose brackets are open."
  (save-excursion
    (back-to-indentation)
    (let ((open (nth 9 (syntax-ppss))))
      (when open
        (goto-char (car open))))
    (current-indentation)))

(defun scarp--line-opens-block-p ()
  "Return non-nil when this line ends with `:' outside comments and strings."
  (save-excursion
    (end-of-line)
    (skip-chars-backward " \t")
    (and (eq (char-before) ?:)
         (let ((state (syntax-ppss (1- (point)))))
           (not (or (nth 3 state) (nth 4 state) (nth 1 state)))))))

(defun scarp--indent-levels ()
  "Return the levels this line may have, or nil to leave it alone.
The value is (DEFAULT LOW HIGH): the level for a new line and the range a
line may already have.  A statement may close blocks down to level 0.  A
line inside brackets continues the line that opens them, one or two levels
deeper; it goes two by default when that line opens a block, so that it
stands apart from the body."
  (save-excursion
    (back-to-indentation)
    (let* ((state (syntax-ppss))
           (open (nth 9 state)))
      (cond
       ((nth 3 state) nil)
       (open
        (goto-char (car open))
        (back-to-indentation)
        (let ((base (/ (current-indentation) tab-width)))
          (list (+ base (if (looking-at-p scarp--block-head-regexp) 2 1))
                (+ base 1)
                (+ base 2))))
       (t
        (let ((deepest 0))
          (when (zerop (forward-line -1))
            (while (and (looking-at-p "[ \t]*$") (not (bobp)))
              (forward-line -1))
            (unless (looking-at-p "[ \t]*$")
              (setq deepest (/ (scarp--statement-indentation) tab-width))
              (when (scarp--line-opens-block-p)
                (setq deepest (1+ deepest)))))
          (list deepest 0 deepest)))))))

(defun scarp-indent-line ()
  "Indent the current line with tabs as SCARP code.
A line goes one level deeper than a line ending in `:', or as deep as the
statement before it, or out to a block it closes.  A line inside brackets
goes one or two levels deeper than the line that opens them.  A line
already at a level it may have is left alone; repeating the command steps
it out one level at a time, back to the deepest after the shallowest.
Preserve the contents of multiline strings."
  (interactive)
  (let ((levels (scarp--indent-levels)))
    (when levels
      (pcase-let* ((`(,default ,low ,high) levels)
                   (current (current-indentation))
                   (blank (save-excursion (back-to-indentation) (eolp)))
                   (valid (and (zerop (% current tab-width))
                               (<= low (/ current tab-width) high)))
                   (level (cond
                           ((and (eq this-command last-command)
                                 (memq this-command '(indent-for-tab-command scarp-indent-line))
                                 valid)
                            (let ((level (1- (/ current tab-width))))
                              (if (< level low) high level)))
                           ((and valid (not blank)) (/ current tab-width))
                           (t default)))
                   (offset (- (current-column) current)))
        (indent-line-to (* level tab-width))
        (when (> offset 0)
          (move-to-column (+ (current-indentation) offset)))))))

;;; Definitions and references by `scarpc refs'

(defconst scarp-conf-file-name ".scarp-mode.conf"
  "File next to a program's entry file that records it, as a plist.")

(defvar-local scarp--entry-cache nil
  "The entry file of this buffer's program, once found.")

(defun scarp--read-conf (file)
  "Return the plist in FILE, or nil when it holds none."
  (with-temp-buffer
    (insert-file-contents file)
    (let ((plist (ignore-errors (read (current-buffer)))))
      (and (listp plist) plist))))

(defun scarp--write-conf (entry)
  "Record ENTRY in the `.scarp-mode.conf' next to it, keeping other settings."
  (let* ((dir (file-name-directory entry))
         (conf (expand-file-name scarp-conf-file-name dir))
         (plist (and (file-exists-p conf) (scarp--read-conf conf))))
    (setq plist (plist-put plist :entry (file-relative-name entry dir)))
    (with-temp-file conf
      (let ((print-length nil)
            (print-level nil))
        (prin1 plist (current-buffer))
        (insert "\n")))
    (message "Wrote %s" conf)))

(defun scarp--ask-entry ()
  "Ask for the program's entry file, record it and return it."
  (let ((entry (expand-file-name
                (read-file-name "SCARP entry file: " nil buffer-file-name t))))
    (scarp--write-conf entry)
    entry))

(defun scarp--entry ()
  "Return the entry file of this buffer's program.
Read it from the nearest `.scarp-mode.conf', or ask for it and record it."
  (or (and scarp--entry-cache (file-exists-p scarp--entry-cache) scarp--entry-cache)
      (setq scarp--entry-cache
            (let* ((dir (locate-dominating-file
                         (or buffer-file-name default-directory)
                         scarp-conf-file-name))
                   (entry (and dir (plist-get
                                    (scarp--read-conf
                                     (expand-file-name scarp-conf-file-name dir))
                                    :entry))))
              (if (stringp entry)
                  (expand-file-name entry dir)
                (scarp--ask-entry))))))

(defun scarp-set-entry ()
  "Ask for the entry file of the program and record it in `.scarp-mode.conf'."
  (interactive)
  (let ((entry (scarp--ask-entry)))
    (dolist (buffer (buffer-list))
      (with-current-buffer buffer
        (when (derived-mode-p 'scarp-mode)
          (setq scarp--entry-cache nil))))
    (setq scarp--entry-cache entry)))

(defun scarp--refs (subject limit)
  "Return the uses of SUBJECT that `scarpc refs' finds, at most LIMIT.
SUBJECT is a name or FILE:LINE:COL.  Each use is a plist with :at, :kind
and :text."
  (when (and (buffer-modified-p)
             (y-or-n-p (format "Save %s first? " (buffer-name))))
    (save-buffer))
  (let ((entry (scarp--entry)))
    (with-temp-buffer
      (condition-case err
          (call-process scarp-compiler nil (list t nil) nil
                        "refs" "--json" "--limit" (number-to-string limit)
                        entry subject)
        (file-missing
         (user-error "Cannot run %s: %s" scarp-compiler (error-message-string err))))
      (let* ((json (condition-case nil
                       (json-parse-string (buffer-string)
                                          :object-type 'plist
                                          :array-type 'list
                                          :false-object nil)
                     (json-parse-error
                      (user-error "scarpc refs: %s" (string-trim (buffer-string))))))
             (result (car (plist-get json :results))))
        (unless (plist-get result :ok)
          (user-error "scarpc refs: %s %s"
                      (plist-get result :code) (plist-get result :message)))
        (plist-get result :found)))))

(defun scarp--xref (use)
  "Return the xref for USE, a plist from `scarp--refs'."
  (let ((at (plist-get use :at)))
    (unless (string-match "\\`\\(.*\\):\\([0-9]+\\):\\([0-9]+\\)\\'" at)
      (error "scarpc refs: bad position %s" at))
    (xref-make (format "%s  %s" (plist-get use :kind) (plist-get use :text))
               (xref-make-file-location
                (match-string 1 at)
                (string-to-number (match-string 2 at))
                (1- (string-to-number (match-string 3 at)))))))

(defun scarp--subject (identifier)
  "Return the `scarpc refs' subject for IDENTIFIER: its position, else its name."
  (or (get-text-property 0 'scarp-pos identifier)
      (substring-no-properties identifier)))

(defun scarp--xref-backend ()
  "The xref backend of `scarp-mode'."
  'scarp)

(cl-defmethod xref-backend-identifier-at-point ((_backend (eql scarp)))
  (let ((bounds (bounds-of-thing-at-point 'symbol)))
    (when bounds
      (let ((name (buffer-substring-no-properties (car bounds) (cdr bounds))))
        (if buffer-file-name
            (save-excursion
              (goto-char (car bounds))
              (propertize name 'scarp-pos
                          (format "%s:%d:%d" (expand-file-name buffer-file-name)
                                  (line-number-at-pos)
                                  (1+ (- (position-bytes (point))
                                         (position-bytes (line-beginning-position)))))))
          name)))))

(cl-defmethod xref-backend-identifier-completion-table ((_backend (eql scarp)))
  nil)

(cl-defmethod xref-backend-definitions ((_backend (eql scarp)) identifier)
  (mapcar #'scarp--xref
          (seq-filter (lambda (use)
                        (string-suffix-p "(declaration)" (plist-get use :kind)))
                      (scarp--refs (scarp--subject identifier) 1))))

(cl-defmethod xref-backend-references ((_backend (eql scarp)) identifier)
  (mapcar #'scarp--xref (scarp--refs (scarp--subject identifier) 100000)))

(defvar scarp-mode-map
  (let ((map (make-sparse-keymap)))
    (define-key map (kbd "M-.") #'xref-find-definitions)
    (define-key map (kbd "M-?") #'xref-find-references)
    map)
  "Keymap for `scarp-mode'.")

;;;###autoload
(define-derived-mode scarp-mode prog-mode "SCARP"
  "Major mode for editing SCARP source files.
\\<scarp-mode-map>Use \\[indent-for-tab-command] to indent code.
Use \\[comment-dwim] to insert or edit comments.
Use \\[xref-find-definitions] to go to the declaration of the name at point
and \\[xref-find-references] to list its uses."
  :syntax-table scarp-mode-syntax-table
  (setq-local font-lock-defaults '(scarp-font-lock-keywords))
  (setq-local indent-line-function #'scarp-indent-line)
  (setq-local indent-tabs-mode t)
  (setq-local tab-width scarp-indent-offset)
  (setq-local comment-start "# ")
  (setq-local comment-end "")
  (setq-local comment-start-skip "#+[ \t]*")
  (setq-local parse-sexp-ignore-comments t)
  (setq-local imenu-generic-expression scarp-imenu-generic-expression)
  (add-hook 'xref-backend-functions #'scarp--xref-backend nil t))

;;;###autoload
(add-to-list 'auto-mode-alist '("\\.scarp\\'" . scarp-mode))

(provide 'scarp-mode)

;;; scarp-mode.el ends here
